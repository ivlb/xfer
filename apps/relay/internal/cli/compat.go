package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"

	"github.com/qiniu-kit/xfer/apps/relay/internal/config"
	"github.com/qiniu-kit/xfer/apps/relay/internal/domain"
	"github.com/qiniu-kit/xfer/apps/relay/internal/workflows"
)

type workflowConfig struct {
	Provider       string `json:"provider"`
	AccessKey      string `json:"accessKey"`
	SecretKey      string `json:"secretKey"`
	Bucket         string `json:"bucket"`
	Prefix         string `json:"prefix"`
	HarborRegistry string `json:"harborRegistry,omitempty"`
	HarborProject  string `json:"harborProject,omitempty"`
}

func readWorkflowConfig(path string) (workflowConfig, error) {
	var cfg workflowConfig
	f, err := os.Open(path)
	if err != nil {
		return cfg, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || (runtime.GOOS != "windows" && info.Mode().Perm()&0077 != 0) {
		return cfg, errors.New("invalid workflow file permissions")
	}
	b, err := io.ReadAll(io.LimitReader(f, 64<<10))
	if err != nil || json.Unmarshal(b, &cfg) != nil || !cfg.valid() {
		return workflowConfig{}, errors.New("invalid workflow configuration")
	}
	return cfg, nil
}

func writeWorkflowConfig(path string, cfg workflowConfig) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".workflow-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	err = json.NewEncoder(f).Encode(cfg)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

func workflow(ctx context.Context, name string, args []string, in io.Reader, out, stderr io.Writer) int {
	if len(args) == 1 && (args[0] == "help" || args[0] == "--help" || args[0] == "-h") {
		fmt.Fprint(out, workflowUsage[name])
		return 0
	}
	projectOverride := ""
	if name == "hub" {
		var err error
		projectOverride, args, err = parseHubArgs(args)
		if err != nil {
			return fail(err, false, out, stderr, "")
		}
	}
	paths, err := config.ResolvePaths()
	if err != nil {
		return fail(err, false, out, stderr, "")
	}
	path := filepath.Join(filepath.Dir(paths.Config), "workflow.json")
	if name == "init" {
		if len(args) != 0 {
			return fail(domain.E(domain.InvalidConfig, "用法: xfer init"), false, out, stderr, "")
		}
		if err := workflowInit(ctx, in, out, path); err != nil {
			return fail(err, false, out, stderr, "")
		}
		return 0
	}
	cfg, err := readWorkflowConfig(path)
	if err != nil {
		return fail(domain.E(domain.InvalidConfig, "全局配置缺失、无效或权限过宽；请运行 xfer init"), false, out, stderr, "")
	}
	targetProject := cfg.HarborProject
	if name == "hub" {
		if cfg.HarborRegistry == "" || strings.HasPrefix(cfg.HarborRegistry, "-") {
			return fail(domain.E(domain.InvalidConfig, "请运行 xfer init 配置有效的 Hub 地址"), false, out, stderr, "")
		}
		if projectOverride != "" {
			targetProject = projectOverride
		} else if targetProject == "" {
			targetProject = defaultHubProject
		}
		if !validHubProject(targetProject) {
			return fail(domain.E(domain.InvalidConfig, "配置中的 harborProject 不是有效的 Hub 项目"), false, out, stderr, "")
		}
	}
	qshell := os.Getenv("XFER_QSHELL")
	if qshell == "" {
		qshell, _ = exec.LookPath("qshell")
	}
	if qshell == "" {
		qshell, err = ensureQshell(ctx, paths.Data)
		if err != nil {
			return fail(err, false, out, stderr, "")
		}
	}
	if name == "__qiniu-upload" {
		if err := uploadWorkflowFiles(ctx, qshell, cfg, paths.Data, args, out, stderr); err != nil {
			if ctx.Err() != nil {
				return 130
			}
			return fail(domain.E(domain.Internal, err.Error()), false, out, stderr, "")
		}
		return 0
	}
	if name == "upload" && len(args) > 0 && args[0] != "init" && args[0] != "login" && args[0] != "delete-prefix" {
		if err := prepareUpload(ctx, qshell, cfg, paths.Data, args, out, stderr); err != nil {
			return fail(err, false, out, stderr, "")
		}
		return 0
	}
	if name == "download" && len(args) > 0 && args[0] != "login" && args[0] != "init" {
		filtered := make([]string, 0, len(args))
		for _, arg := range args {
			if arg == "--non-interactive" {
				continue
			} else {
				filtered = append(filtered, arg)
			}
		}
		args = filtered
		if len(args) == 0 {
			return fail(domain.E(domain.InvalidConfig, workflowUsage[name]), false, out, stderr, "")
		}
		if err := downloadWorkflow(ctx, qshell, cfg, paths.Data, args, out, stderr); err != nil {
			if ctx.Err() != nil {
				return 130
			}
			return fail(err, false, out, stderr, "")
		}
		return 0
	}
	cfg.HarborProject = targetProject
	if name == "hub" && args[0] != "login" && args[0] != "pull" {
		input := args[0]
		if input == "push" {
			input = args[1]
		}
		_, statErr := os.Stat(input)
		if strings.HasPrefix(input, "@") || os.IsNotExist(statErr) {
			if err := relayImagesToHub(ctx, qshell, cfg, paths.Data, input, out, stderr); err != nil {
				return fail(err, false, out, stderr, "")
			}
			return 0
		}
	}
	if err := runWorkflowScript(ctx, name, args, qshell, cfg, paths.Data, in, out, stderr); err != nil {
		if ctx.Err() != nil {
			return 130
		}
		var exit *exec.ExitError
		if errors.As(err, &exit) && exit.ExitCode() > 0 {
			return exit.ExitCode()
		}
		return fail(err, false, out, stderr, "")
	}
	return 0
}

func runWorkflowScript(ctx context.Context, name string, args []string, qshell string, cfg workflowConfig, data string, in io.Reader, out, stderr io.Writer) error {
	script, err := workflows.Script(name)
	if err != nil {
		return domain.E(domain.Internal, "缺少工作流脚本")
	}
	cmd := exec.CommandContext(ctx, "bash", append([]string{"-c", string(script), "xfer " + name}, args...)...)
	cancelWorkflowTree(cmd)
	executable, err := os.Executable()
	if err != nil {
		return err
	}
	cmd.Env = append(os.Environ(),
		"XFER_EXECUTABLE="+executable,
		"XFER_UPLOAD_CHILD=1",
		"XFER_QSHELL="+qshell,
		"WORKDIR="+filepath.Join(data, "workflow"),
		"QINIU_AK="+cfg.AccessKey, "QINIU_SK="+cfg.SecretKey,
		"QINIU_BUCKET="+cfg.Bucket, "QINIU_PREFIX="+cfg.Prefix,
		"QINIU_ACCOUNT=xfer-"+cfg.Bucket,
		"HARBOR_REGISTRY="+cfg.HarborRegistry, "HARBOR_PROJECT="+cfg.HarborProject)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = in, out, stderr
	return cmd.Run()
}

var workflowUsage = map[string]string{
	"init": "用法: xfer init\n",
	"upload": `SSH: xfer upload <文件>
七牛: xfer upload <文件|目录|HTTP(S) URL|镜像> [七牛文件前缀]
      xfer upload @<镜像列表文件>
      xfer upload init|login
      xfer upload delete-prefix <七牛对象前缀>
自动识别来源并准备到中转。URL 按路径最后一段命名；镜像和镜像列表使用配置的 images/ 前缀。
镜像批量逐项执行，失败时显示项目并停止。可用 DOCKER_DEFAULT_PLATFORM=linux/amd64 选择拉取与打包平台。
`,
	"download": `SSH: xfer download <文件名>  (保存到当前目录，远端保留)
七牛: xfer download <文件名|镜像> [下载目录]
      xfer download @<镜像列表文件> [下载目录]
      xfer download ./<本地目的目录>
      xfer download prefix <七牛对象前缀> [下载目录]
      xfer download login
先查中转精确文件，文件默认写当前目录并拒绝覆盖。镜像从中转校验下载后自动导入 Docker。
镜像列表逐项下载并导入，失败时显示项目并停止。缺失镜像请用 xfer upload 准备到中转。
prefix 只下载指定范围并保留归档。远端对象保留。
`,
	"hub": `用法: xfer hub [-p|--project <项目>] <镜像|本地镜像包|@镜像列表文件>
      xfer hub <镜像|本地镜像包|@镜像列表文件> [-p|--project <项目>]
      xfer hub @<镜像列表文件> [-p|--project <项目>]
      xfer hub pull <镜像>
      xfer hub login
优先下载中转镜像并校验导入，完整缺失时从源 Registry 拉取，再推送 Hub。
列表逐项处理，失败时显示项目并停止。目标项目优先级：本次参数 > 已配置项目 > public。
`,
}

const defaultHubProject = "public"

var hubProjectPattern = regexp.MustCompile(`^[a-z0-9]+([._-][a-z0-9]+)*$`)

func validHubProject(project string) bool {
	return len(project) <= 255 && hubProjectPattern.MatchString(project)
}

func parseHubArgs(args []string) (string, []string, error) {
	var project string
	var operands []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch arg {
		case "--project", "-p":
			if project != "" {
				return "", nil, domain.E(domain.InvalidConfig, "Hub 项目参数只能指定一次")
			}
			if i+1 >= len(args) || !validHubProject(args[i+1]) {
				return "", nil, domain.E(domain.InvalidConfig, "-p / --project 需要有效的 Hub 项目名（1 至 255 个字符，小写字母、数字及间隔符 . _ -）")
			}
			i++
			project = args[i]
		default:
			if arg == "" || strings.HasPrefix(arg, "-") || arg == "help" {
				return "", nil, domain.E(domain.InvalidConfig, workflowUsage["hub"])
			}
			operands = append(operands, arg)
		}
	}
	if len(operands) != 0 {
		want := 1
		switch operands[0] {
		case "pull", "push":
			want = 2
		}
		if len(operands) == want && (operands[0] != "login" || project == "") {
			return project, operands, nil
		}
	}
	return "", nil, domain.E(domain.InvalidConfig, workflowUsage["hub"])
}

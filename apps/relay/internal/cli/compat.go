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
	if name == "upload" && len(args) > 0 && !strings.HasPrefix(args[0], "@") && args[0] != "init" && args[0] != "login" && args[0] != "delete-prefix" {
		if info, statErr := os.Stat(args[0]); statErr == nil && (info.IsDir() || info.Mode().IsRegular()) {
			kind, prefix := "file", cfg.Prefix+"/files"
			if info.IsDir() {
				kind = "dir"
			}
			if len(args) > 1 && args[1] != "" {
				prefix = args[1]
			}
			if err := uploadWorkflowFiles(ctx, qshell, cfg, paths.Data, []string{kind, args[0], prefix}, out, stderr); err != nil {
				if ctx.Err() != nil {
					return 130
				}
				return fail(domain.E(domain.Internal, err.Error()), false, out, stderr, "")
			}
			return 0
		}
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
	script, err := workflows.Script(name)
	if err != nil {
		return fail(domain.E(domain.Internal, "缺少工作流脚本"), false, out, stderr, "")
	}
	cmd := exec.CommandContext(ctx, "bash", append([]string{"-c", string(script), "xfer " + name}, args...)...)
	if name == "upload" {
		cancelWorkflowTree(cmd)
	}
	executable, err := os.Executable()
	if err != nil {
		return fail(err, false, out, stderr, "")
	}
	cmd.Env = append(os.Environ(),
		"XFER_EXECUTABLE="+executable,
		"XFER_UPLOAD_CHILD=1",
		"XFER_QSHELL="+qshell,
		"WORKDIR="+filepath.Join(paths.Data, "workflow"),
		"QINIU_AK="+cfg.AccessKey, "QINIU_SK="+cfg.SecretKey,
		"QINIU_BUCKET="+cfg.Bucket, "QINIU_PREFIX="+cfg.Prefix,
		"QINIU_ACCOUNT=xfer-"+cfg.Bucket,
		"HARBOR_REGISTRY="+cfg.HarborRegistry, "HARBOR_PROJECT="+targetProject)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = in, out, stderr
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return 130
		}
		var exit *exec.ExitError
		if errors.As(err, &exit) && exit.ExitCode() > 0 {
			return exit.ExitCode()
		}
		return fail(domain.E(domain.Internal, "无法运行工作流脚本，请检查 Bash 是否可用"), false, out, stderr, "")
	}
	return 0
}

var workflowUsage = map[string]string{
	"init":   "用法: xfer init\n",
	"upload": "SSH: xfer upload <文件>\n七牛: xfer upload <文件|目录|镜像> [七牛前缀]\n      xfer upload @<镜像列表文件>\n      xfer upload init|login\n      xfer upload delete-prefix <七牛对象前缀>\n",
	"download": `SSH: xfer download <文件名>  (保存到当前目录，远端保留)
七牛: xfer download <文件名|镜像|@镜像列表文件> [下载目录]
      xfer download ./<本地目的目录>  (接收配置前缀/files/，拒绝覆盖)
      xfer download prefix <七牛对象前缀> [下载目录]
      xfer download login
七牛先查精确文件和已有镜像。镜像的归档及两个校验文件均缺失时，有明确来源的镜像会在本机拉取、上传中转，再校验下载。
首次获取需要 Docker、zstd、Registry 网络和七牛写权限。可用 DOCKER_DEFAULT_PLATFORM=linux/amd64 指定平台。
半套镜像会报错并保留远端。缺失普通文件和显式前缀无法推断来源。下载完成后保留远端对象。
`,
	"hub": `用法: xfer hub [-p|--project <项目>] <镜像|本地镜像包|@镜像列表文件>
      xfer hub <镜像|本地镜像包|@镜像列表文件> [-p|--project <项目>]
      xfer hub pull <镜像>
      xfer hub login
目标项目优先级：本次参数 > 已配置项目 > public。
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

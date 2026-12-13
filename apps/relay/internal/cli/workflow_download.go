package cli

import (
	"bufio"
	"context"
	"crypto/sha1"
	"encoding/base64"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/qiniu-kit/xfer/apps/relay/internal/domain"
	"golang.org/x/term"
)

type downloadObject struct {
	key, hash string
	size      int64
}

type workflowDownload struct {
	ctx           context.Context
	qshell, stage string
	cfg           workflowConfig
	stderr        io.Writer
}

func (d workflowDownload) run(args ...string) error {
	cmd := exec.CommandContext(d.ctx, d.qshell, append([]string{"--local"}, args...)...)
	cmd.Dir = d.stage
	cmd.Stdout, cmd.Stderr = d.stderr, d.stderr
	if args[0] == "delete" {
		// Report only object ordinals, never raw provider URLs, credentials or response bodies.
		cmd.Stdout, cmd.Stderr = io.Discard, io.Discard
	}
	if err := cmd.Run(); err != nil {
		if d.ctx.Err() != nil {
			return d.ctx.Err()
		}
		return domain.E(domain.Internal, "Kodo command failed; local files and remaining remote objects preserved")
	}
	return nil
}

func (d workflowDownload) list(prefix string, exact bool) ([]downloadObject, error) {
	clean := strings.TrimSuffix(prefix, "/")
	if !safeDownloadKey(clean) {
		return nil, domain.E(domain.InvalidPath, "unsafe Kodo object prefix")
	}
	name := filepath.Join(d.stage, "metadata.txt")
	args := []string{"listbucket2", d.cfg.Bucket, "--show-fields", "Key,Hash,FileSize", "--prefix", prefix, "--max-retry", "0", "-o", name}
	// The exact key sorts before any longer neighbour. Never scan its namespace.
	if exact {
		args = append(args, "--limit", "1", "--api-limit", "1")
	}
	if err := d.run(args...); err != nil {
		return nil, err
	}
	b, err := os.ReadFile(name)
	if err != nil {
		return nil, err
	}
	var objects []downloadObject
	seen := map[string]bool{}
	for _, line := range strings.Split(string(b), "\n") {
		line = strings.TrimSuffix(line, "\r")
		if line == "" || line == "Key\tHash\tFileSize" {
			continue
		}
		fields := strings.Split(line, "\t")
		key := fields[0]
		if !strings.HasPrefix(key, prefix) || !safeDownloadKey(key) || seen[key] {
			return nil, domain.E(domain.InvalidPath, "Kodo returned an unsafe or out-of-prefix object key")
		}
		seen[key] = true
		if exact && key != prefix {
			continue
		}
		if len(fields) != 3 {
			return nil, domain.E(domain.CorruptState, "Kodo object missing content hash or size")
		}
		size, err := strconv.ParseInt(fields[2], 10, 64)
		hash, hashErr := base64.URLEncoding.DecodeString(fields[1])
		if err != nil || size < 0 || hashErr != nil || len(hash) != 21 || (hash[0] != 0x16 && hash[0] != 0x96) {
			return nil, domain.E(domain.CorruptState, "invalid Kodo object hash or size")
		}
		objects = append(objects, downloadObject{key, fields[1], size})
	}
	return objects, nil
}

func safeDownloadKey(key string) bool {
	// Remote keys are POSIX paths; a colon in an image reference is valid on every host.
	return key != "" && key != "." && key != ".." && !path.IsAbs(key) && !strings.HasPrefix(key, "../") && path.Clean(key) == key && !strings.ContainsAny(key, "\x00\n\r\t\\")
}

func confirmDownloadDelete(ctx context.Context, in io.Reader, stderr io.Writer) (bool, error) {
	for _, name := range []string{"CI", "CONTINUOUS_INTEGRATION", "GITHUB_ACTIONS"} {
		switch strings.ToLower(strings.TrimSpace(os.Getenv(name))) {
		case "", "0", "false":
		default:
			return false, nil
		}
	}
	f, ok := in.(*os.File)
	if !ok || !term.IsTerminal(int(f.Fd())) {
		return false, nil
	}
	fmt.Fprint(stderr, "下载成功后是否删除远端文件？[y/N] ")
	answer := make(chan bool, 1)
	go func() {
		line, err := bufio.NewReader(io.LimitReader(in, 128)).ReadString('\n')
		line = strings.TrimSpace(line)
		answer <- err == nil && (strings.EqualFold(line, "y") || strings.EqualFold(line, "yes"))
	}()
	select {
	case <-ctx.Done():
		return false, ctx.Err()
	case confirmed := <-answer:
		return confirmed, nil
	}
}

// Match common.sh mirror_image_ref and image_to_path, including legacy docker.io aliases.
func downloadImageKey(prefix, image string) string {
	parts := strings.SplitN(image, "/", 2)
	if len(parts) == 1 {
		image = "docker/" + image
	} else if parts[0] == "docker.io" {
		image = "docker/" + strings.TrimPrefix(parts[1], "library/")
	} else if parts[0] != "docker" && parts[0] != "localhost" && !strings.ContainsAny(parts[0], ".:") {
		image = "docker/" + image
	}
	return prefix + "/images/" + strings.NewReplacer(":", "/", "@", "/").Replace(image) + ".tar.zst"
}

func downloadWorkflow(ctx context.Context, qshell string, cfg workflowConfig, data string, args []string, in io.Reader, out, stderr io.Writer) error {
	arg := args[0]
	explicit := arg == "prefix" || arg == "object" || arg == "objects"
	if len(args) > 3 || (!explicit && len(args) > 2) || (explicit && len(args) < 2) {
		return domain.E(domain.InvalidConfig, workflowUsage["download"])
	}
	remove, err := confirmDownloadDelete(ctx, in, stderr)
	if err != nil {
		return err
	}
	stage, err := os.MkdirTemp("", "xfer-receive-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	d := workflowDownload{ctx, qshell, stage, cfg, stderr}
	if err := d.run("account", "-w", cfg.AccessKey, cfg.SecretKey, "xfer-"+cfg.Bucket); err != nil {
		return err
	}
	dest, strip := ".", cfg.Prefix+"/files/"
	var objects []downloadObject
	var images []string
	switch {
	case explicit:
		strip = ""
		objects, err = d.list(args[1], false)
		if len(args) == 3 {
			dest = args[2]
		} else {
			dest = filepath.Join(data, "workflow", "download", filepath.Base(stage))
		}
	case len(args) == 1 && (filepath.IsAbs(arg) || strings.HasPrefix(arg, "./") || strings.HasPrefix(arg, "../")):
		dest = arg
		objects, err = d.list(strip, false)
	default:
		if len(args) == 2 {
			dest = args[1]
		}
		if strings.HasPrefix(arg, "@") {
			b, e := os.ReadFile(arg[1:])
			if e != nil {
				return e
			}
			for _, line := range strings.Split(string(b), "\n") {
				line = strings.TrimSpace(line)
				if line != "" && !strings.HasPrefix(line, "#") {
					images = append(images, downloadImageKey(cfg.Prefix, line))
				}
			}
		} else {
			objects, err = d.list(strip+arg, true)
			if err == nil && len(objects) == 0 {
				images = append(images, downloadImageKey(cfg.Prefix, arg))
			}
		}
		if err == nil && len(images) > 0 {
			strip = ""
			if len(args) == 1 {
				dest = filepath.Join(data, "workflow", "download", filepath.Base(stage))
			}
			for _, image := range images {
				for _, suffix := range []string{"", ".ref", ".sha256"} {
					item, e := d.list(image+suffix, true)
					if e != nil {
						return e
					}
					if len(item) != 1 {
						return domain.E(domain.NotFound, "image archive or verification sidecar not found")
					}
					objects = append(objects, item[0])
				}
			}
		}
	}
	if err != nil {
		return err
	}
	if len(objects) == 0 {
		return domain.E(domain.NotFound, "no files under the configured Kodo files prefix")
	}
	if explicit {
		isImage := func(key string) bool {
			return strings.Contains(key, "/images/") && !strings.HasPrefix(key, cfg.Prefix+"/files/")
		}
		selected := map[string]bool{}
		for _, object := range objects {
			selected[object.key] = true
			if isImage(object.key) && strings.HasSuffix(object.key, ".tar.zst") {
				images = append(images, object.key)
			}
		}
		if remove {
			for _, object := range objects {
				if !isImage(object.key) {
					continue
				}
				archive := strings.TrimSuffix(strings.TrimSuffix(object.key, ".sha256"), ".ref")
				if strings.HasSuffix(archive, ".tar.zst") && (!selected[archive] || !selected[archive+".ref"] || !selected[archive+".sha256"]) {
					return domain.E(domain.InvalidConfig, "image cleanup requires the archive and both verification sidecars; remote objects preserved")
				}
			}
		}
	}
	if err := receiveWorkflowObjects(d, objects, images, strip, dest, out); err != nil {
		return err
	}
	if !remove {
		fmt.Fprintln(stderr, "下载已校验并保存；远端文件保留。")
		return nil
	}
	// Recheck before deleting. The provider has no atomic compare-and-delete operation.
	for _, object := range objects {
		current, e := d.list(object.key, true)
		if e != nil {
			return e
		}
		if len(current) != 1 || current[0] != object {
			return domain.E(domain.Conflict, "remote object changed after download; no objects deleted")
		}
	}
	// Data before verification sidecars; stop at the first failure and retain local evidence.
	for i, object := range objects {
		if err := ctx.Err(); err != nil {
			fmt.Fprintf(stderr, "远端清理取消：已确认删除 %d/%d，其余 %d 个未尝试；本地完整文件保留。\n", i, len(objects), len(objects)-i)
			return err
		}
		if err := d.run("delete", cfg.Bucket, object.key); err != nil {
			fmt.Fprintf(stderr, "远端清理未完成：已确认删除 %d/%d；对象 %d 删除未确认，其后 %d 个未尝试；本地完整文件保留。\n", i, len(objects), i+1, len(objects)-i-1)
			return err
		}
		fmt.Fprintf(stderr, "远端对象 %d/%d：已确认删除。\n", i+1, len(objects))
	}
	return nil
}

// Qiniu Etag hashes 4 MiB blocks; it is not an MD5 or a hex SHA256 digest.
func verifyDownloadContent(in io.Reader, object downloadObject) error {
	var blocks []byte
	var size int64
	for {
		h := sha1.New()
		n, err := io.CopyN(h, in, 4<<20)
		size += n
		if n > 0 || len(blocks) == 0 {
			blocks = append(blocks, h.Sum(nil)...)
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
	}
	result := append([]byte{0x16}, blocks...)
	if len(blocks) > sha1.Size {
		hash := sha1.Sum(blocks)
		result = append([]byte{0x96}, hash[:]...)
	}
	if size != object.size || base64.URLEncoding.EncodeToString(result) != object.hash {
		return domain.E(domain.ChecksumMismatch, "received file does not match Kodo content hash and size")
	}
	return nil
}

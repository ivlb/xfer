package cli

import (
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
	if err := os.Remove(name); err != nil && !os.IsNotExist(err) {
		return nil, err
	}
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
		if len(fields) != 3 {
			return nil, domain.E(domain.CorruptState, "Kodo object missing content hash or size")
		}
		size, err := strconv.ParseInt(fields[2], 10, 64)
		if err != nil {
			return nil, domain.E(domain.CorruptState, "invalid Kodo object hash or size")
		}
		object, err := downloadMetadata(key, fields[1], size)
		if err != nil {
			return nil, err
		}
		if !exact || key == prefix {
			objects = append(objects, object)
		}
	}
	return objects, nil
}

func downloadMetadata(key, etag string, size int64) (downloadObject, error) {
	hash, err := base64.URLEncoding.DecodeString(etag)
	if err != nil || size < 0 || len(hash) != 21 || (hash[0] != 0x16 && hash[0] != 0x96) {
		return downloadObject{}, domain.E(domain.CorruptState, "invalid Kodo object hash or size")
	}
	return downloadObject{key, etag, size}, nil
}

func safeDownloadKey(key string) bool {
	// Remote keys are POSIX paths; a colon in an image reference is valid on every host.
	return key != "" && key != "." && key != ".." && !path.IsAbs(key) && !strings.HasPrefix(key, "../") && path.Clean(key) == key && !strings.ContainsAny(key, "\x00\n\r\t\\")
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

func downloadWorkflow(ctx context.Context, qshell string, cfg workflowConfig, data string, args []string, out, stderr io.Writer) error {
	if len(args) == 0 {
		return domain.E(domain.InvalidConfig, workflowUsage["download"])
	}
	arg := args[0]
	explicit := arg == "prefix" || arg == "object" || arg == "objects"
	if len(args) > 3 || (!explicit && len(args) > 2) || (explicit && len(args) < 2) {
		return domain.E(domain.InvalidConfig, workflowUsage["download"])
	}
	var inputs []string
	batch := strings.HasPrefix(arg, "@")
	if batch {
		var err error
		inputs, err = readImageList(arg[1:])
		if err != nil {
			return err
		}
	}
	d, cleanup, err := openWorkflowDownload(ctx, qshell, cfg, stderr)
	if err != nil {
		return err
	}
	defer cleanup()
	if batch {
		for _, input := range inputs {
			dest := ""
			if len(args) == 2 {
				dest = args[1]
			}
			if err := d.downloadImage(input, data, dest, out); err != nil {
				return imageOperationError("download", input, err)
			}
			fmt.Fprintf(out, "镜像已导入 Docker：%s\n", input)
		}
		return nil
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
			dest = filepath.Join(data, "workflow", "download", filepath.Base(d.stage))
		}
	case len(args) == 1 && (filepath.IsAbs(arg) || strings.HasPrefix(arg, "./") || strings.HasPrefix(arg, "../")):
		dest = arg
		objects, err = d.list(strip, false)
	default:
		if len(args) == 2 {
			dest = args[1]
		}
		objects, err = d.exactObjects(strip + arg)
		if err == nil && len(objects) == 0 {
			if !canFetchImage(arg) {
				return domain.E(domain.NotFound, "file not found in Kodo; no image reference to receive")
			}
			imageDest := ""
			if len(args) == 2 {
				imageDest = args[1]
			}
			if err := d.downloadImage(arg, data, imageDest, out); err != nil {
				return err
			}
			fmt.Fprintf(out, "镜像已导入 Docker：%s\n", arg)
			return nil
		}
	}
	if err != nil {
		return err
	}
	if len(objects) == 0 {
		return domain.E(domain.NotFound, "no files under the requested Kodo prefix")
	}
	if explicit {
		for _, object := range objects {
			if strings.Contains(object.key, "/images/") && !strings.HasPrefix(object.key, cfg.Prefix+"/files/") && strings.HasSuffix(object.key, ".tar.zst") {
				images = append(images, object.key)
			}
		}
	}
	if err := receiveWorkflowObjects(d, objects, images, strip, dest, out); err != nil {
		return err
	}
	fmt.Fprintln(stderr, "文件已校验并保存；远端文件保留。")
	return nil
}

func openWorkflowDownload(ctx context.Context, qshell string, cfg workflowConfig, stderr io.Writer) (workflowDownload, func(), error) {
	stage, err := os.MkdirTemp("", "xfer-receive-*")
	if err != nil {
		return workflowDownload{}, nil, err
	}
	d := workflowDownload{ctx, qshell, stage, cfg, stderr}
	cleanup := func() { _ = os.RemoveAll(stage) }
	if err := d.run("account", "-w", cfg.AccessKey, cfg.SecretKey, "xfer-"+cfg.Bucket); err != nil {
		cleanup()
		return workflowDownload{}, nil, err
	}
	return d, cleanup, nil
}

func (d workflowDownload) downloadImage(input, data, dest string, out io.Writer) error {
	archive := downloadImageKey(d.cfg.Prefix, input)
	objects, err := d.imageObjects(archive)
	if err != nil {
		return err
	}
	if len(objects) == 0 {
		return domain.E(domain.NotFound, "image is missing from Kodo; prepare it with xfer upload "+input)
	}
	return d.receiveImage(objects, archive, data, dest, out)
}

func (d workflowDownload) receiveImage(objects []downloadObject, archive, data, dest string, out io.Writer) error {
	if dest == "" {
		root := filepath.Join(data, "workflow", "download")
		if err := os.MkdirAll(root, 0700); err != nil {
			return err
		}
		var err error
		dest, err = os.MkdirTemp(root, "image-")
		if err != nil {
			return err
		}
	}
	if err := receiveWorkflowObjects(d, objects, []string{archive}, "", dest, out); err != nil {
		return err
	}
	filename := filepath.Join(dest, filepath.FromSlash(archive))
	ref, err := os.ReadFile(filename + ".ref")
	if err != nil {
		return err
	}
	image := strings.TrimSpace(string(ref))
	if !canFetchImage(image) || downloadImageKey(d.cfg.Prefix, image) != archive {
		return domain.E(domain.CorruptState, "image reference sidecar does not match the requested relay image")
	}
	if err := runWorkflowScript(d.ctx, "load-image", []string{filename}, d.qshell, d.cfg, data, nil, out, d.stderr); err != nil {
		return fmt.Errorf("Docker import failed; verified archive retained at %s: %w", filename, err)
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

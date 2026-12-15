package cli

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/qiniu-kit/xfer/apps/relay/internal/domain"
)

func readImageList(filename string) ([]string, error) {
	data, err := os.ReadFile(filename)
	if err != nil {
		return nil, err
	}
	var images []string
	seen := make(map[string]bool)
	for index, line := range strings.Split(string(data), "\n") {
		image := strings.TrimSpace(line)
		if image == "" || strings.HasPrefix(image, "#") {
			continue
		}
		if !canFetchImage(image) {
			return nil, domain.E(domain.InvalidConfig, fmt.Sprintf("invalid image at %s:%d", filename, index+1))
		}
		key := downloadImageKey("", image)
		if !seen[key] {
			images = append(images, image)
			seen[key] = true
		}
	}
	if len(images) == 0 {
		return nil, domain.E(domain.InvalidConfig, "image list is empty")
	}
	return images, nil
}

func imageOperationError(operation, image string, err error) error {
	return domain.E(domain.Code(err), fmt.Sprintf("%s image %q failed: %v", operation, image, err))
}

func prepareUpload(ctx context.Context, tool string, cfg workflowConfig, data string, args []string, out, stderr io.Writer) error {
	if len(args) == 0 || len(args) > 2 {
		return domain.E(domain.InvalidConfig, workflowUsage["upload"])
	}
	input, prefix := args[0], cfg.Prefix+"/files"
	if len(args) == 2 {
		prefix = args[1]
	}
	if strings.HasPrefix(input, "@") {
		if len(args) != 1 {
			return domain.E(domain.InvalidConfig, "image lists use the configured image prefix")
		}
		images, err := readImageList(input[1:])
		if err != nil {
			return err
		}
		return uploadImages(ctx, tool, cfg, data, images, out, stderr)
	}
	if strings.Contains(input, "://") {
		return uploadURL(ctx, tool, cfg, data, input, prefix, out, stderr)
	}
	info, err := os.Stat(input)
	if err == nil {
		kind := "file"
		if info.IsDir() {
			kind = "dir"
		}
		return uploadWorkflowFiles(ctx, tool, cfg, data, []string{kind, input, prefix}, out, stderr)
	}
	if !os.IsNotExist(err) {
		return err
	}
	if !canFetchImage(input) {
		return domain.E(domain.NotFound, "local source not found; provide an existing path, HTTP(S) URL, or image reference")
	}
	if len(args) != 1 {
		return domain.E(domain.InvalidConfig, "images use the configured image prefix")
	}
	return uploadImages(ctx, tool, cfg, data, []string{input}, out, stderr)
}

func uploadImages(ctx context.Context, tool string, cfg workflowConfig, data string, images []string, out, stderr io.Writer) error {
	d, cleanup, err := openWorkflowDownload(ctx, tool, cfg, stderr)
	if err != nil {
		return err
	}
	defer cleanup()
	for _, image := range images {
		archive := downloadImageKey(cfg.Prefix, image)
		if _, err := d.ensureRelayImage(data, image, archive, out); err != nil {
			return imageOperationError("upload", image, err)
		}
		fmt.Fprintf(out, "镜像已在中转：%s\n  object: %s\n  ref: %s.ref\n  sha: %s.sha256\n", image, archive, archive, archive)
	}
	return nil
}

func uploadURL(ctx context.Context, tool string, cfg workflowConfig, data, source, prefix string, out, stderr io.Writer) error {
	address, err := url.Parse(source)
	if err != nil || (address.Scheme != "https" && address.Scheme != "http") || address.Host == "" || address.User != nil || address.Fragment != "" {
		return domain.E(domain.InvalidConfig, "provide an HTTP(S) file URL without embedded credentials or fragment")
	}
	name := path.Base(address.Path)
	if strings.HasSuffix(address.Path, "/") || !safeDownloadKey(name) || strings.Contains(name, "/") {
		return domain.E(domain.InvalidPath, "file URL must end in a safe filename")
	}
	root := filepath.Join(data, "workflow", "url-downloads")
	if err := os.MkdirAll(root, 0700); err != nil {
		return err
	}
	stage, err := os.MkdirTemp(root, "file-")
	if err != nil {
		return err
	}
	filename := filepath.Join(stage, name)
	fmt.Fprintf(stderr, "获取 URL 文件：%s；失败时本地文件保留在 %s\n", name, stage)
	fetchCtx, cancel := context.WithTimeout(ctx, 30*time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(fetchCtx, http.MethodGet, address.String(), nil)
	if err != nil {
		return domain.E(domain.InvalidConfig, "invalid file URL")
	}
	client := &http.Client{CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 5 || (req.URL.Scheme != "https" && req.URL.Scheme != "http") || req.URL.User != nil || (via[len(via)-1].URL.Scheme == "https" && req.URL.Scheme != "https") {
			return fmt.Errorf("file URL redirect rejected")
		}
		return nil
	}}
	resp, err := client.Do(req)
	if err != nil {
		return domain.E(domain.Internal, "file URL request failed; no relay upload started")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return domain.E(domain.Internal, fmt.Sprintf("file URL returned HTTP %d; no relay upload started", resp.StatusCode))
	}
	file, err := os.OpenFile(filename, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	n, copyErr := io.Copy(file, resp.Body)
	closeErr := file.Close()
	if copyErr != nil || closeErr != nil || (resp.ContentLength >= 0 && n != resp.ContentLength) {
		return domain.E(domain.Internal, "file URL transfer incomplete; no relay upload started; local partial file preserved")
	}
	if err := uploadWorkflowFiles(ctx, tool, cfg, data, []string{"file", filename, prefix}, out, stderr); err != nil {
		return err
	}
	fmt.Fprintf(out, "URL 文件已在中转：%s/%s\n", strings.TrimSuffix(prefix, "/"), name)
	return os.RemoveAll(stage)
}

func relayImagesToHub(ctx context.Context, tool string, cfg workflowConfig, data, input string, out, stderr io.Writer) error {
	images := []string{input}
	if strings.HasPrefix(input, "@") {
		var err error
		images, err = readImageList(input[1:])
		if err != nil {
			return err
		}
	}
	for _, image := range images {
		if !canFetchImage(image) || strings.Contains(image, "@") {
			return domain.E(domain.InvalidConfig, "Hub requires tagged or untagged image references; digest pushes are unsupported")
		}
	}
	d, cleanup, err := openWorkflowDownload(ctx, tool, cfg, stderr)
	if err != nil {
		return err
	}
	defer cleanup()
	for _, image := range images {
		archive := downloadImageKey(cfg.Prefix, image)
		objects, err := d.imageObjects(archive)
		if err == nil {
			if len(objects) == 0 {
				fmt.Fprintf(stderr, "中转缺少 %s，从源 Registry 拉取后推送 Hub。\n", image)
				err = runWorkflowScript(ctx, "hub", []string{"pull", image}, tool, cfg, data, nil, out, stderr)
			} else {
				err = d.receiveImage(objects, archive, data, "", out)
				if err == nil {
					err = runWorkflowScript(ctx, "push-loaded", []string{image}, tool, cfg, data, nil, out, stderr)
				}
			}
		}
		if err != nil {
			return imageOperationError("hub", image, err)
		}
		fmt.Fprintf(out, "镜像已推送 Hub：%s\n", image)
	}
	return nil
}

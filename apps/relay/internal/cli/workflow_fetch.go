package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/qiniu-kit/xfer/apps/relay/internal/domain"
	"github.com/qiniu-kit/xfer/apps/relay/internal/lock"
	"github.com/qiniu-kit/xfer/apps/relay/internal/workflows"
	"github.com/qiniu/go-sdk/v7/auth"
	"github.com/qiniu/go-sdk/v7/client"
	"github.com/qiniu/go-sdk/v7/storagev2/apis"
	"github.com/qiniu/go-sdk/v7/storagev2/uplog"
)

var (
	imageComponent = regexp.MustCompile(`^[a-z0-9]+(?:(?:[.]|__?|-+)[a-z0-9]+)*$`)
	imageRegistry  = regexp.MustCompile(`^(?:[A-Za-z0-9]+(?:-[A-Za-z0-9]+)*(?:[.][A-Za-z0-9]+(?:-[A-Za-z0-9]+)*)*|\[[a-fA-F0-9:]+\])(?::[0-9]+)?$`)
	imageTag       = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]{0,127}$`)
	imageDigest    = regexp.MustCompile(`^sha256:[a-f0-9]{64}$`)
)

func canFetchImage(input string) bool {
	name, digest, digested := strings.Cut(input, "@")
	if digested && !imageDigest.MatchString(digest) {
		return false
	}
	lastSlash := strings.LastIndexByte(name, '/')
	tagged := false
	if colon := strings.LastIndexByte(name, ':'); colon > lastSlash {
		if !imageTag.MatchString(name[colon+1:]) {
			return false
		}
		name, tagged = name[:colon], true
	}
	if len(name) > 255 {
		return false
	}
	parts := strings.Split(name, "/")
	explicit := false
	if len(parts) > 1 {
		host := parts[0]
		explicit = host == "localhost" || strings.ContainsAny(host, ".:")
		if explicit && !imageRegistry.MatchString(host) {
			return false
		}
		if explicit || host == "docker" {
			parts = parts[1:]
		}
	}
	for _, part := range parts {
		if !imageComponent.MatchString(part) {
			return false
		}
	}
	return tagged || digested || explicit
}

// A list miss is followed by an exact Stat. Only Kodo's object-not-found
// response permits a write, even when a qshell version exits zero on list errors.
func (d workflowDownload) exactObjects(key string) ([]downloadObject, error) {
	objects, err := d.list(key, true)
	if err != nil || len(objects) != 0 {
		return objects, err
	}
	uplog.DisableUplog()
	ctx, cancel := context.WithTimeout(d.ctx, 20*time.Second)
	defer cancel()
	api := apis.NewStorage(nil)
	info, err := api.StatObject(ctx, &apis.StatObjectRequest{
		Entry: d.cfg.Bucket + ":" + key, Credentials: auth.New(d.cfg.AccessKey, d.cfg.SecretKey),
	}, nil)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		var status *client.ErrorInfo
		if errors.As(err, &status) {
			switch status.Code {
			case 612:
				return nil, nil
			case 401, 403:
				return nil, domain.E(domain.AuthFailed, "Kodo object metadata access denied")
			}
		}
		return nil, domain.E(domain.Internal, "Kodo exact object metadata request failed")
	}
	if info.Status != 0 {
		return nil, domain.E(domain.Internal, "Kodo object is disabled")
	}
	object, err := downloadMetadata(key, info.Hash, info.Size)
	if err != nil {
		return nil, err
	}
	return []downloadObject{object}, nil
}

var imageSuffixes = [...]string{"", ".ref", ".sha256"}

func (d workflowDownload) imageObjects(archive string) ([]downloadObject, error) {
	var objects []downloadObject
	var missing []string
	for _, suffix := range imageSuffixes {
		key := archive + suffix
		item, err := d.exactObjects(key)
		if err != nil {
			return nil, fmt.Errorf("Kodo metadata for %q: %w", key, err)
		}
		if len(item) == 0 {
			missing = append(missing, key)
		}
		objects = append(objects, item...)
	}
	if len(objects) != 0 && len(missing) != 0 {
		return nil, domain.E(domain.Conflict, "incomplete Kodo image; existing objects preserved; missing: "+strings.Join(missing, ", "))
	}
	return objects, nil
}

var errDownloadAvailable = errors.New("download became available during image preparation")

func (d workflowDownload) resolveImage(data, input, archive, fileKey string, batch bool, out io.Writer) ([]downloadObject, error) {
	if !safeDownloadKey(archive) || strings.Contains(input, "://") {
		return nil, domain.E(domain.NotFound, "no automatic source for this Kodo download")
	}
	objects, err := d.imageObjects(archive)
	if err != nil || len(objects) != 0 {
		return objects, err
	}
	if !canFetchImage(input) {
		return nil, domain.E(domain.NotFound, "Kodo object is missing and has no automatic source; use a tagged image, a digest, or an explicit registry")
	}

	handle, err := lock.Acquire(filepath.Join(data, "workflow", "downloads", uploadID(d.cfg.Bucket, archive)+".lock"))
	if err != nil {
		return nil, fmt.Errorf("cannot lock Kodo image %q for automatic fetch: %w", archive, err)
	}
	defer handle.Release()

	// Check again inside the local lock and then under the upload destination locks.
	check := func() ([]downloadObject, error) {
		if !batch {
			item, err := d.exactObjects(fileKey)
			if err != nil || len(item) != 0 {
				return item, err
			}
		}
		return d.imageObjects(archive)
	}
	objects, err = check()
	if err != nil || len(objects) != 0 {
		return objects, err
	}
	fmt.Fprintf(d.stderr, "Kodo 中转缺少 %s，开始从 Registry 获取。\n", input)
	staged, err := os.MkdirTemp(d.stage, "relay-image-")
	if err != nil {
		return nil, err
	}
	if err := prepareRelayImage(d.ctx, data, staged, input, out, d.stderr); err != nil {
		return nil, err
	}

	prefix := d.cfg.Prefix + "/images/"
	relative := strings.TrimPrefix(archive, prefix)
	err = uploadWorkflow(d.ctx, d.qshell, d.cfg, data, []string{"dir", staged, prefix}, out, d.stderr,
		&imageUpload{archive: relative, beforeCommit: func() error {
			var err error
			objects, err = check()
			if err == nil && len(objects) != 0 {
				return errDownloadAvailable
			}
			return err
		}})
	if errors.Is(err, errDownloadAvailable) {
		return objects, nil
	}
	if err != nil && !errors.Is(err, errUploadObjectExists) {
		return nil, err
	}
	objects, checkErr := d.imageObjects(archive)
	if checkErr != nil {
		return nil, checkErr
	}
	if len(objects) == 0 {
		return nil, domain.E(domain.Internal, "Kodo image upload could not be confirmed; existing objects preserved")
	}
	return objects, nil
}

func prepareRelayImage(ctx context.Context, data, staged, input string, out, stderr io.Writer) error {
	script, err := workflows.Script("prepare-image")
	if err != nil {
		return err
	}
	cmd := exec.CommandContext(ctx, "bash", "-c", string(script), "xfer prepare image", input, staged)
	cmd.Env = append(os.Environ(), "WORKDIR="+filepath.Join(data, "workflow"))
	cmd.Stdout, cmd.Stderr = out, stderr
	cancelWorkflowTree(cmd)
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return domain.E(domain.Internal, "image fetch or packaging failed; see preceding Docker or packaging error")
	}
	return nil
}

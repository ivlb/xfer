package cli

import (
	"archive/tar"
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"

	"github.com/qiniu-kit/xfer/apps/relay/internal/domain"
)

// Stage only validated keys, then publish beneath an opened destination without overwriting.
func receiveWorkflowObjects(d workflowDownload, objects []downloadObject, images []string, prefix, dest string, out io.Writer) error {
	stage := d.stage
	list := filepath.Join(stage, "keys.txt")
	var keys []string
	for _, object := range objects {
		rel := strings.TrimPrefix(object.key, prefix)
		if rel == "" || !filepath.IsLocal(rel) {
			return domain.E(domain.InvalidPath, "unsafe destination path")
		}
		keys = append(keys, object.key)
	}
	if err := os.WriteFile(list, []byte(strings.Join(keys, "\n")+"\n"), 0600); err != nil {
		return err
	}
	if err := os.MkdirAll(dest, 0700); err != nil {
		return err
	}
	root, err := os.OpenRoot(dest)
	if err != nil {
		return err
	}
	defer root.Close()
	for _, key := range keys {
		rel := strings.TrimPrefix(key, prefix)
		if _, err := root.Lstat(rel); !os.IsNotExist(err) {
			return domain.E(domain.Conflict, "destination already exists or cannot be safely accessed: "+rel)
		}
		parent := ""
		for _, part := range strings.Split(path.Dir(rel), "/") {
			parent = path.Join(parent, part)
			info, err := root.Lstat(parent)
			if os.IsNotExist(err) {
				err = root.Mkdir(parent, 0700)
			} else if err == nil && (!info.IsDir() || info.Mode()&os.ModeSymlink != 0) {
				return domain.E(domain.InvalidPath, "destination parent must be a real directory")
			}
			if err != nil {
				return err
			}
		}
	}
	payload := filepath.Join(stage, "payload")
	failures := filepath.Join(stage, "failures.txt")
	if err := d.run("qdownload2", "--bucket="+d.cfg.Bucket, "--key-file="+list, "--dest-dir="+payload, "--check-hash", "--check-size", "--failure-list="+failures); err != nil {
		return err
	}
	if b, err := os.ReadFile(failures); err != nil && !os.IsNotExist(err) || len(b) != 0 {
		return domain.E(domain.Internal, "Kodo download incomplete; destination files preserved")
	}
	// Validate the entire batch before creating any destination file.
	for _, key := range keys {
		info, err := os.Lstat(filepath.Join(payload, filepath.FromSlash(key)))
		if err != nil || !info.Mode().IsRegular() {
			return domain.E(domain.InvalidPath, "Kodo download missing or not a regular file")
		}
	}
	for _, object := range objects {
		f, err := os.Open(filepath.Join(payload, filepath.FromSlash(object.key)))
		if err != nil {
			return err
		}
		err = verifyDownloadContent(f, object)
		f.Close()
		if err != nil {
			return err
		}
	}
	for _, image := range images {
		archive := filepath.Join(payload, filepath.FromSlash(image))
		if err := verifyImageArchive(d.ctx, archive, archive+".sha256"); err != nil {
			return err
		}
	}
	for _, object := range objects {
		if err := d.ctx.Err(); err != nil {
			return err
		}
		key := object.key
		rel := strings.TrimPrefix(key, prefix)
		src, err := os.Open(filepath.Join(payload, filepath.FromSlash(key)))
		if err != nil {
			return err
		}
		dst, err := root.OpenFile(rel, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			src.Close()
			return domain.E(domain.Conflict, "destination exists or cannot be created: "+rel)
		}
		_, copyErr := io.Copy(dst, src)
		src.Close()
		if copyErr == nil {
			copyErr = dst.Sync()
		}
		if copyErr == nil {
			_, copyErr = dst.Seek(0, io.SeekStart)
		}
		if copyErr == nil {
			copyErr = verifyDownloadContent(dst, object)
		}
		closeErr := dst.Close()
		if copyErr != nil || closeErr != nil {
			root.Remove(rel)
			return domain.E(domain.Internal, "cannot save received file")
		}
		fmt.Fprintln(out, filepath.Join(dest, filepath.FromSlash(rel)))
	}
	return d.ctx.Err()
}

// verifyImageArchive validates the sidecar digest and fully decodes a safe tar stream without extracting it.
func verifyImageArchive(ctx context.Context, archive, sidecar string) error {
	want, err := os.ReadFile(sidecar)
	if err != nil {
		return domain.E(domain.ChecksumMismatch, "image SHA256 sidecar missing")
	}
	f, err := os.Open(archive)
	if err != nil {
		return err
	}
	defer f.Close()
	h := sha256.New()
	if _, err = io.Copy(h, f); err != nil {
		return err
	}
	if strings.TrimSpace(string(want)) == "" || strings.Fields(string(want))[0] != fmt.Sprintf("%x", h.Sum(nil)) {
		return domain.E(domain.ChecksumMismatch, "image SHA256 mismatch")
	}
	cmd := exec.CommandContext(ctx, "zstd", "-dc", "--", archive)
	stream, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err = cmd.Start(); err != nil {
		return domain.E(domain.Internal, "zstd decode unavailable")
	}
	tr, count := tar.NewReader(stream), 0
	for {
		hdr, next := tr.Next()
		if next == io.EOF {
			break
		}
		if next != nil || !filepath.IsLocal(hdr.Name) || strings.Contains(hdr.Name, "\\") {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
			return domain.E(domain.ChecksumMismatch, "invalid image tar structure")
		}
		count++
	}
	_, drain := io.Copy(io.Discard, stream)
	wait := cmd.Wait()
	if drain != nil || wait != nil || count == 0 {
		return domain.E(domain.ChecksumMismatch, "image archive failed complete decode")
	}
	return ctx.Err()
}

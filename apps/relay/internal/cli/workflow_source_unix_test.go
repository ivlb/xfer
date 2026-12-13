//go:build !windows

package cli

import (
	"context"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func TestUploadRejectsFIFOAndSymlinkTarget(t *testing.T) {
	root := t.TempDir()
	pipe := filepath.Join(root, "pipe")
	if err := syscall.Mkfifo(pipe, 0600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "link")
	if err := os.Symlink(pipe, link); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{pipe, link} {
		if _, err := snapshotUpload(context.Background(), path, "", true); err == nil {
			t.Fatalf("accepted FIFO source %s", path)
		}
		// Simulates the open after a previously checked regular path is replaced by a FIFO.
		f, err := openUploadSource(path)
		if err != nil {
			t.Fatal(err)
		}
		info, err := f.Stat()
		f.Close()
		if err != nil || info.Mode().IsRegular() {
			t.Fatalf("nonblocking open must expose actual non-regular type: %v", err)
		}
	}
}

func TestUploadResolvedDataRootBoundary(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "source")
	data := filepath.Join(source, "state")
	if err := os.MkdirAll(data, 0700); err != nil {
		t.Fatal(err)
	}
	sourceLink, dataLink := filepath.Join(root, "source-link"), filepath.Join(root, "state-link")
	os.Symlink(source, sourceLink)
	os.Symlink(data, dataLink)
	for _, pair := range [][2]string{{source, data}, {sourceLink, data}, {source, dataLink}, {sourceLink, dataLink}, {source, filepath.Join(data, "missing")}} {
		err := uploadWorkflowFiles(context.Background(), "must-not-start", workflowConfig{}, pair[1], []string{"dir", pair[0], "files"}, os.Stdout, os.Stderr)
		if err == nil || err.Error() != "upload source directory must not contain the Xfer data or upload-state directory" {
			t.Fatalf("%v: %v", pair, err)
		}
	}
	if _, err := os.Stat(filepath.Join(data, "workflow")); !os.IsNotExist(err) {
		t.Fatal("rejected layout created upload state")
	}
	workflow := filepath.Join(data, "workflow")
	os.MkdirAll(workflow, 0700)
	if err := uploadWorkflowFiles(context.Background(), "must-not-start", workflowConfig{}, data, []string{"dir", workflow, "files"}, os.Stdout, os.Stderr); err == nil {
		t.Fatal("source containing the snapshot root but not the data root was accepted")
	}
	if _, err := os.Stat(filepath.Join(workflow, "uploads")); !os.IsNotExist(err) {
		t.Fatal("rejected source created an upload-state directory")
	}
}

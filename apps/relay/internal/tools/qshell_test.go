package tools

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"fmt"
	"github.com/qiniu-kit/xfer/apps/relay/internal/domain"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestEnsureQshellVerifiesAndInstallsAtomically(t *testing.T) {
	var archive bytes.Buffer
	gz := gzip.NewWriter(&archive)
	tarw := tar.NewWriter(gz)
	binary := []byte("fake qshell")
	if err := tarw.WriteHeader(&tar.Header{Name: "qshell", Mode: 0700, Size: int64(len(binary))}); err != nil {
		t.Fatal(err)
	}
	if _, err := tarw.Write(binary); err != nil {
		t.Fatal(err)
	}
	if err := tarw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(archive.Bytes()) }))
	defer server.Close()
	hash := fmt.Sprintf("%x", sha256.Sum256(archive.Bytes()))
	root := t.TempDir()
	path, err := ensureQshell(context.Background(), root, "darwin-amd64", server.URL, hash, server.Client())
	if err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != string(binary) {
		t.Fatalf("installed qshell: %q %v", got, err)
	}
	if info, err := os.Stat(filepath.Join(root, "tools", "qshell-2.22.1-darwin-amd64", "qshell")); err != nil || info.Mode().Perm() != 0700 {
		t.Fatalf("permissions: %v", err)
	}
}

func TestEnsureQshellRejectsChecksumWithoutReplacing(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("tampered")) }))
	defer server.Close()
	root := t.TempDir()
	_, err := ensureQshell(context.Background(), root, "darwin-amd64", server.URL, "0000000000000000000000000000000000000000000000000000000000000000", server.Client())
	if domain.Code(err) != domain.ChecksumMismatch {
		t.Fatalf("error = %v", err)
	}
	if _, statErr := os.Stat(filepath.Join(root, "tools", "qshell-2.22.1-darwin-amd64", "qshell")); !os.IsNotExist(statErr) {
		t.Fatalf("tampered binary was installed: %v", statErr)
	}
}

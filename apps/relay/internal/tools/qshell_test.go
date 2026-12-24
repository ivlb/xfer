package tools

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ivlb/xfer/apps/relay/internal/domain"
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
	var progress bytes.Buffer
	path, err := ensureQshell(context.Background(), root, "darwin-amd64", server.URL, hash, server.Client(), &progress)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(progress.String(), "qshell 下载 100%") || strings.Contains(progress.String(), "\r") {
		t.Fatalf("known-length progress: %q", progress.String())
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != string(binary) {
		t.Fatalf("installed qshell: %q %v", got, err)
	}
	if info, err := os.Stat(filepath.Join(root, "tools", "qshell-2.22.1-darwin-amd64", "qshell")); err != nil || info.Mode().Perm() != 0700 {
		t.Fatalf("permissions: %v", err)
	}
	progress.Reset()
	if _, err := ensureQshell(context.Background(), root, "darwin-amd64", server.URL, hash, server.Client(), &progress); err != nil || progress.Len() != 0 {
		t.Fatalf("cached archive reported download: %v %q", err, progress.String())
	}
	if err := os.WriteFile(filepath.Join(root, "tools", "qshell-2.22.1-darwin-amd64", "qshell.tar.gz"), []byte("corrupt cache"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := ensureQshell(context.Background(), root, "darwin-amd64", server.URL, hash, server.Client(), &progress); err != nil ||
		!strings.Contains(progress.String(), "qshell 下载 100%") {
		t.Fatalf("corrupt cache was not redownloaded: %v %q", err, progress.String())
	}
	progress.Reset()
	unknown := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.(http.Flusher).Flush()
		_, _ = w.Write(archive.Bytes())
	}))
	defer unknown.Close()
	if _, err := ensureQshell(context.Background(), t.TempDir(), "darwin-amd64", unknown.URL, hash, unknown.Client(), &progress); err != nil ||
		!strings.Contains(progress.String(), "qshell 下载已收 ") || strings.Contains(progress.String(), "\r") {
		t.Fatalf("unknown-length progress: %v %q", err, progress.String())
	}
}

func TestEnsureQshellCanceledBodyKeepsOldBinaryAndRetries(t *testing.T) {
	started := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("partial"))
		w.(http.Flusher).Flush()
		close(started)
		<-r.Context().Done()
	}))
	defer server.Close()
	root := t.TempDir()
	dir := filepath.Join(root, "tools", "qshell-2.22.1-darwin-amd64")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	old := filepath.Join(dir, "qshell")
	if err := os.WriteFile(old, []byte("old binary"), 0700); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	go func() { <-started; cancel() }()
	var progress bytes.Buffer
	_, err := ensureQshell(ctx, root, "darwin-amd64", server.URL, "expected", server.Client(), &progress)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled download returned %v", err)
	}
	if strings.Contains(progress.String(), "100%") {
		t.Fatalf("canceled download reported complete: %q", progress.String())
	}
	if got, _ := os.ReadFile(old); string(got) != "old binary" {
		t.Fatalf("old binary changed: %q", got)
	}
	if _, err := os.Stat(filepath.Join(dir, "qshell.tar.gz")); !os.IsNotExist(err) {
		t.Fatal("partial archive cached")
	}
	// A retry reaches the server again rather than trusting an incomplete download.
	retry := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte("different")) }))
	defer retry.Close()
	if _, err := ensureQshell(context.Background(), root, "darwin-amd64", retry.URL, "expected", retry.Client(), nil); domain.Code(err) != domain.ChecksumMismatch {
		t.Fatalf("retry error: %v", err)
	}
}

func TestEnsureQshellRejectsChecksumWithoutReplacing(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("tampered")) }))
	defer server.Close()
	root := t.TempDir()
	_, err := ensureQshell(context.Background(), root, "darwin-amd64", server.URL, "0000000000000000000000000000000000000000000000000000000000000000", server.Client(), nil)
	if domain.Code(err) != domain.ChecksumMismatch {
		t.Fatalf("error = %v", err)
	}
	if _, statErr := os.Stat(filepath.Join(root, "tools", "qshell-2.22.1-darwin-amd64", "qshell")); !os.IsNotExist(statErr) {
		t.Fatalf("tampered binary was installed: %v", statErr)
	}
}

package cli

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestUploadRetryClassification(t *testing.T) {
	for _, tc := range []struct {
		text string
		want bool
	}{
		{"write: broken pipe", true}, {"connection reset by peer", true},
		{"unexpected EOF", true}, {"status code: 503", true},
		{`{"code":429}`, true}, {"HTTP 401 broken pipe", false},
		{"bad token: i/o timeout", false}, {"file exists", false},
		{"invalid config", false}, {"unknown tool failure", false},
	} {
		if got := retryableUpload(tc.text); got != tc.want {
			t.Errorf("%q retry=%v want %v", tc.text, got, tc.want)
		}
	}
	for _, text := range []string{"", "Uploading [1/1, 100.0%]", "Success: 0 Failure: 1", "Success: 0 Failure: 0"} {
		if uploadConfirmed(text) {
			t.Errorf("unconfirmed success: %q", text)
		}
	}
	if !uploadConfirmed("File FlowInfo\nHash: fixture-etag") {
		t.Fatal("confirmed final summary rejected")
	}
}

func TestUploadSnapshotChangesDespiteSameSizeAndMtime(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "payload.bin")
	os.WriteFile(source, []byte("first"), 0600)
	info, _ := os.Stat(source)
	first, err := snapshotUpload(context.Background(), source, filepath.Join(root, "a"), true)
	if err != nil {
		t.Fatal(err)
	}
	os.WriteFile(source, []byte("other"), 0600)
	os.Chtimes(source, info.ModTime(), info.ModTime())
	second, err := snapshotUpload(context.Background(), source, filepath.Join(root, "b"), true)
	if err != nil || first[0].SHA256 == second[0].SHA256 {
		t.Fatal("changed source reused content identity", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := snapshotUpload(ctx, source, filepath.Join(root, "c"), true); err != context.Canceled {
		t.Fatalf("cancelled snapshot: %v", err)
	}
}

func TestUploadSourceContainsFilesystemIdentity(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "source")
	data := filepath.Join(source, "state")
	if err := os.MkdirAll(data, 0700); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(source)
	if err != nil {
		t.Fatal(err)
	}
	for _, state := range []string{source, data, filepath.Join(data, "missing", "uploads")} {
		if contained, err := uploadSourceContains(info, state); err != nil || !contained {
			t.Fatalf("contained state %s: %v, %v", state, contained, err)
		}
	}
	alias := filepath.Join(root, "SOURCE")
	aliasInfo, err := os.Stat(alias)
	if err == nil && os.SameFile(info, aliasInfo) {
		for _, state := range []string{alias, filepath.Join(alias, "state", "not-created", "uploads")} {
			if contained, err := uploadSourceContains(info, state); err != nil || !contained {
				t.Fatalf("same-file case alias %s: %v, %v", state, contained, err)
			}
		}
	} else {
		// On a case-sensitive volume, similarly spelled but distinct directories must stay distinct.
		if err := os.MkdirAll(alias, 0700); err != nil {
			t.Fatal(err)
		}
		if contained, err := uploadSourceContains(info, filepath.Join(alias, "state")); err != nil || contained {
			t.Fatalf("distinct case-sensitive directory: %v, %v", contained, err)
		}
	}
	for _, state := range []string{root, filepath.Join(root, "SOURCE-state", "missing")} {
		if contained, err := uploadSourceContains(info, state); err != nil || contained {
			t.Fatalf("non-contained state %s: %v, %v", state, contained, err)
		}
	}
	link := filepath.Join(root, "state-link")
	if err := os.Symlink(data, link); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	if contained, err := uploadSourceContains(info, filepath.Join(link, "missing")); err != nil || !contained {
		t.Fatalf("missing state under symlink ancestor: %v, %v", contained, err)
	}
}

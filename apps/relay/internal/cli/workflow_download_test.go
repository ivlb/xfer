package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestUnknownCommandBeforeConfig(t *testing.T) {
	home := t.TempDir()
	t.Setenv("XFER_HOME", home)
	if err := os.WriteFile(filepath.Join(home, "config.yaml"), []byte("broken: ["), 0600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"down"}, {"down", "--json"}} {
		var out, stderr bytes.Buffer
		if code := Run(context.Background(), args, &out, &stderr); code != 2 {
			t.Fatalf("exit %d", code)
		}
		if len(args) == 2 {
			var got result
			if err := json.Unmarshal(out.Bytes(), &got); err != nil || got.ErrorCode != "INVALID_CONFIG" || got.Status != "failed" || stderr.Len() != 0 {
				t.Fatalf("json %s stderr %s: %v", out.String(), stderr.String(), err)
			}
		} else {
			for _, want := range []string{`unknown command "down"`, "xfer upload --help", "xfer download --help", "xfer init", "xfer config show", "xfer test", "xfer version", "xfer help"} {
				if !strings.Contains(stderr.String(), want) {
					t.Fatalf("missing %s in %s", want, stderr.String())
				}
			}
		}
	}
}

func TestDownloadImageLegacyMapping(t *testing.T) {
	for _, image := range []string{"nginx:alpine", "docker/nginx:alpine", "docker.io/library/nginx:alpine"} {
		if got := downloadImageKey("mirror", image); got != "mirror/images/docker/nginx/alpine.tar.zst" {
			t.Fatal(got)
		}
	}
	if !safeDownloadKey("mirror/files/nginx:alpine") {
		t.Fatal("remote image probe must accept POSIX keys on every platform")
	}
	for _, key := range []string{"", ".", "..", "../outside", "/absolute", "a/../outside", "a\\outside", "a\nnext"} {
		if safeDownloadKey(key) {
			t.Fatalf("accepted unsafe key %q", key)
		}
	}
}

func TestDownloadEtag(t *testing.T) {
	// Independent known vectors for empty and one small block; runtime fixtures cover multiblock.
	for _, tc := range []struct{ body, hash string }{{"", "Fto5o-5ea0sNMlW_75VgGJCv2AcJ"}, {"hello", "Fqr0xh3cxeii2r7eDztILNmuqUNN"}} {
		object := downloadObject{hash: tc.hash, size: int64(len(tc.body))}
		if err := verifyDownloadContent(strings.NewReader(tc.body), object); err != nil {
			t.Fatal(err)
		}
		if err := verifyDownloadContent(strings.NewReader(tc.body+"!"), object); err == nil {
			t.Fatal("accepted corruption")
		}
	}
}

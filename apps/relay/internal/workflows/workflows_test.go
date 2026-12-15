package workflows

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestHubUsesQiniuArchive(t *testing.T) {
	home := filepath.Join(t.TempDir(), "work dir")
	if err := os.MkdirAll(home, 0700); err != nil {
		t.Fatal(err)
	}
	tools := map[string]string{
		"qshell": `case "$1" in
  account) exit 0 ;;
  qdownload2)
    for arg in "$@"; do
      case "$arg" in
        --dest-dir=*) dest="${arg#*=}" ;;
        --prefix=*) prefix="${arg#*=}" ;;
      esac
    done
    mkdir -p "$(dirname "$dest/$prefix")"
    printf archive > "$dest/$prefix"
    printf 'kubernetesui/dashboard:v2.7.0\n' > "$dest/$prefix.ref"
    echo download-complete ;;
  *) exit 1 ;;
esac`,
		"docker": `printf '%s\n' "$*" >> "$WORKDIR/docker.trace"
case "$1 ${2:-}" in
  'image inspect') test -f "$WORKDIR/loaded" ;;
  load*) cat >/dev/null; touch "$WORKDIR/loaded"; echo 'Loaded image: kubernetesui/dashboard:v2.7.0' ;;
  tag*|push*) exit 0 ;;
  *) exit 1 ;;
esac`,
		"zstd": `case "$1" in
  -t) test -f "$2" ;;
  -dc) cat "$2" ;;
  *) exit 1 ;;
esac`,
	}
	for name, body := range tools {
		if err := os.WriteFile(filepath.Join(home, name), []byte("#!/usr/bin/env bash\nset -eu\n"+body), 0700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", home+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("WORKDIR", home)
	t.Setenv("XFER_QSHELL", filepath.Join(home, "qshell"))
	for name, value := range map[string]string{
		"QINIU_AK": "test-ak", "QINIU_SK": "test-sk", "QINIU_ACCOUNT": "test-account",
		"QINIU_BUCKET": "test-bucket", "QINIU_PREFIX": "mirror",
		"HARBOR_REGISTRY": "hub.invalid", "HARBOR_PROJECT": "public",
		"HARBOR_USERNAME": "", "HARBOR_PASSWORD": "",
	} {
		t.Setenv(name, value)
	}
	script, err := Script("hub")
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("bash", "-c", string(script), "hub", "kubernetesui/dashboard:v2.7.0")
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("hub: %v\nstdout: %s\nstderr: %s", err, &stdout, &stderr)
	}
	if !strings.Contains(stderr.String(), "登录七牛账号: test-account") || strings.Contains(stdout.String(), "登录七牛账号") {
		t.Fatalf("login log must go to stderr: stdout=%s stderr=%s", &stdout, &stderr)
	}
	trace, err := os.ReadFile(filepath.Join(home, "docker.trace"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(trace), "push hub.invalid/public/docker/kubernetesui/dashboard:v2.7.0\n") || strings.Contains(string(trace), "pull ") {
		t.Fatalf("expected Qiniu archive to be loaded and pushed without pulling: %s", trace)
	}
}

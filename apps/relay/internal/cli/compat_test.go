package cli

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/qiniu/go-sdk/v7/client"
)

func TestWorkflowInit(t *testing.T) {
	oldEnsure := ensureQshellWithProgress
	ensureQshellWithProgress = func(_ context.Context, _ string, progress io.Writer) (string, error) {
		fmt.Fprint(progress, "qshell 下载 50%\n")
		return "/tmp/qshell", nil
	}
	t.Cleanup(func() { ensureQshellWithProgress = oldEnsure })
	home := t.TempDir()
	path := filepath.Join(home, "workflow.json")
	var out, stderr bytes.Buffer
	run := func(keys string) error {
		return runWorkflowWizard(context.Background(), bufio.NewReader(strings.NewReader(keys)), &out, &stderr, path)
	}
	if err := run("\x1b[B\r"); err == nil || !os.IsNotExist(statError(path)) {
		t.Fatalf("cancel menu: %v", err)
	}
	if err := run("\x1b[B\x1b[A\rfake-access\rfake-secret\rmy-bucket\r\r\r"); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.String(), "fake-access") || strings.Contains(out.String(), "fake-secret") {
		t.Fatal("credentials echoed")
	}
	if !strings.Contains(stderr.String(), "qshell 下载 50%") || strings.Contains(out.String(), "qshell 下载 50%") {
		t.Fatalf("progress must use stderr: stdout=%q stderr=%q", out.String(), stderr.String())
	}
	cfg, err := readWorkflowConfig(path)
	if err != nil || cfg.AccessKey != "fake-access" || cfg.SecretKey != "fake-secret" || cfg.Bucket != "my-bucket" || cfg.Prefix != "xfer" {
		t.Fatal("wizard did not persist the expected settings", err)
	}
	if err := run("\r\x03"); err == nil {
		t.Fatal("interrupted credential input succeeded")
	}
	if got, err := readWorkflowConfig(path); err != nil || got != cfg {
		t.Fatal("cancel changed the existing configuration", err)
	}
	path = filepath.Join(home, "hub", "workflow.json")
	if err := run("\rfake-access\rfake-secret\rmy-bucket\r\rhub.invalid\r\r"); err != nil {
		t.Fatal(err)
	}
	if got, err := readWorkflowConfig(path); err != nil || got.HarborRegistry != "hub.invalid" || got.HarborProject != "" {
		t.Fatalf("blank project must remain unset in workflow config: %v", err)
	}
}

func statError(path string) error {
	_, err := os.Stat(path)
	return err
}

func TestWorkflowInitReplaceDefaultYes(t *testing.T) {
	oldEnsure := ensureQshellWithProgress
	ensureQshellWithProgress = func(context.Context, string, io.Writer) (string, error) { return "/tmp/qshell", nil }
	t.Cleanup(func() { ensureQshellWithProgress = oldEnsure })
	home := t.TempDir()
	path := filepath.Join(home, "workflow.json")
	oldCfg := workflowConfig{Provider: "qiniu", AccessKey: "old-ak", SecretKey: "old-sk", Bucket: "old-bucket", Prefix: "mirror"}
	if err := writeWorkflowConfig(path, oldCfg); err != nil {
		t.Fatal(err)
	}
	fields := "\rnew-ak\rnew-sk\rnew-bucket\rmirror\r\r"
	var out bytes.Buffer
	run := func(answer string) error {
		out.Reset()
		return runWorkflowWizard(context.Background(), bufio.NewReader(strings.NewReader(fields+answer)), &out, io.Discard, path)
	}
	if err := run("n\r"); err == nil {
		t.Fatal("rejecting replacement succeeded")
	}
	if got, err := readWorkflowConfig(path); err != nil || got != oldCfg {
		t.Fatalf("cancel changed config: %v", err)
	}
	if _, err := os.Stat(path + ".backup"); !os.IsNotExist(err) {
		t.Fatalf("cancel created backup: %v", err)
	}
	if err := run("maybe\r\r"); err != nil {
		t.Fatalf("default Y did not replace: %v\n%s", err, out.String())
	}
	want := workflowConfig{Provider: "qiniu", AccessKey: "new-ak", SecretKey: "new-sk", Bucket: "new-bucket", Prefix: "mirror"}
	if got, err := readWorkflowConfig(path); err != nil || got != want {
		t.Fatalf("replacement not saved: %v %#v", err, got)
	}
	if b, err := os.ReadFile(path + ".backup"); err != nil || !strings.Contains(string(b), `"old-bucket"`) {
		t.Fatalf("backup missing old config: %v %s", err, b)
	}
	if !strings.Contains(out.String(), "是否替换") || !strings.Contains(out.String(), "[Y/n]") {
		t.Fatalf("prompt not shown: %s", out.String())
	}
}

func TestDownloadMissingImagePromptAndCleanup(t *testing.T) {
	const image = "kubernetesui/dashboard:v2.7.0"
	const archive = "xfer/images/docker/kubernetesui/dashboard/v2.7.0.tar.zst"
	cfg := workflowConfig{Provider: "qiniu", AccessKey: "fake-ak", SecretKey: "fake-sk", Bucket: "test", Prefix: "xfer"}
	home := setupCompatWorkflow(t, cfg.Bucket, "")
	stats := stubCompatStat(t, cfg, archive, 612, "xfer/files/"+image)
	if err := writeWorkflowConfig(filepath.Join(home, "workflow.json"), cfg); err != nil {
		t.Fatal(err)
	}
	tempRoot := t.TempDir()
	t.Setenv("TMPDIR", tempRoot)
	var out, stderr bytes.Buffer
	code := Run(context.Background(), []string{"download", image}, &out, &stderr)
	if code != 1 {
		t.Fatalf("exit %d: %s%s", code, out.String(), stderr.String())
	}
	if stats.Load() != 4 {
		t.Fatalf("got %d Kodo stat requests, want 4", stats.Load())
	}
	got := stderr.String()
	for _, want := range []string{"正在查询七牛中转", "NOT_FOUND", "七牛中转缺少镜像", "xfer upload " + image} {
		if !strings.Contains(got, want) {
			t.Fatalf("stderr missing %q: %s", want, got)
		}
	}
	for _, bad := range []string{"[I]", "cache dir", "you can delete", "image archive or verification sidecar not found"} {
		if strings.Contains(got, bad) {
			t.Fatalf("stderr leaked %q: %s", bad, got)
		}
	}
	entries, err := os.ReadDir(tempRoot)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), "xfer-receive-") {
			t.Fatalf("temporary receive directory retained: %s", entry.Name())
		}
	}
}

func TestWorkflowDirectoryPreparesQshell(t *testing.T) {
	home := t.TempDir()
	t.Setenv("XFER_HOME", home)
	t.Setenv("XFER_QSHELL", "")
	t.Setenv("PATH", home)
	qshell := filepath.Join(home, "managed-qshell")
	if err := os.WriteFile(qshell, []byte("#!/bin/sh\nif [ \"$1\" = --local ]; then shift; fi\nif [ \"$1\" = listbucket2 ]; then while [ $# -gt 0 ]; do if [ \"$1\" = -o ]; then shift; : > \"$1\"; break; fi; shift; done; fi\n"), 0700); err != nil {
		t.Fatal(err)
	}
	oldEnsure := ensureQshell
	prepared := false
	ensureQshell = func(context.Context, string) (string, error) { prepared = true; return qshell, nil }
	t.Cleanup(func() { ensureQshell = oldEnsure })
	if err := writeWorkflowConfig(filepath.Join(home, "workflow.json"), workflowConfig{Provider: "qiniu", AccessKey: "fake-ak", SecretKey: "fake-sk", Bucket: "test", Prefix: "scope"}); err != nil {
		t.Fatal(err)
	}
	var out, stderr bytes.Buffer
	code := Run(context.Background(), []string{"download", filepath.Join(home, "received")}, &out, &stderr)
	if !prepared || code != 1 || !strings.Contains(stderr.String(), "NOT_FOUND") {
		t.Fatalf("managed qshell not used for directory receive: prepared=%v code=%d stderr=%s", prepared, code, stderr.String())
	}
}

func TestHubProject(t *testing.T) {
	cfg := workflowConfig{Provider: "qiniu", AccessKey: "fixture-ak", SecretKey: "fixture-sk", Bucket: "fixture", Prefix: "xfer", HarborRegistry: "hub.invalid"}
	home := setupCompatWorkflow(t, cfg.Bucket, "")
	stats := stubCompatStat(t, cfg, "xfer/images/docker/org/team/image/v1.tar.zst", 612)
	t.Setenv("HARBOR_PROJECT", "ambient-project")
	t.Setenv("HARBOR_USERNAME", "fixture-user")
	t.Setenv("HARBOR_PASSWORD", "fixture-only")
	writeCompatFixture(t, home, "docker", `#!/bin/sh
printf '%s\n' "$*" >> "$TRACE"
`)
	for _, tc := range []struct {
		name, configured, project string
		args                      []string
		code                      int
	}{
		{"default", "", "public", []string{"hub", "org/team/image:v1"}, 0},
		{"configured public", "public", "public", []string{"hub", "org/team/image:v1"}, 0},
		{"configured mirror", "mirror", "mirror", []string{"hub", "org/team/image:v1"}, 0},
		{"configured custom", "team.dev_1-prod", "team.dev_1-prod", []string{"hub", "org/team/image:v1"}, 0},
		{"override before", "public", "team-override", []string{"hub", "--project", "team-override", "org/team/image:v1"}, 0},
		{"override after", "team.dev_1-prod", "public", []string{"hub", "org/team/image:v1", "--project", "public"}, 0},
		{"invalid configured", "bad..project", "", []string{"hub", "org/team/image:v1"}, 2},
		{"unsafe override", "mirror", "", []string{"hub", "--project", "../public", "org/team/image:v1"}, 2},
		{"duplicate", "mirror", "", []string{"hub", "-p", "mirror", "org/team/image:v1", "--project", "public"}, 2},
		{"rejected legacy command", "mirror", "", []string{"harbor", "org/team/image:v1"}, 2},
		{"rejected legacy login", "mirror", "", []string{"harbor", "login"}, 2},
		{"rejected legacy help", "mirror", "", []string{"harbor", "--help"}, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(home, "workflow.json")
			cfg.HarborProject = tc.configured
			if err := writeWorkflowConfig(path, cfg); err != nil {
				t.Fatal(err)
			}
			tracePath := filepath.Join(home, "trace")
			if err := os.WriteFile(tracePath, nil, 0600); err != nil {
				t.Fatal(err)
			}
			var out, stderr bytes.Buffer
			before := stats.Load()
			if code := Run(context.Background(), tc.args, &out, &stderr); code != tc.code {
				t.Fatalf("exit %d, want %d: %s%s", code, tc.code, out.String(), stderr.String())
			}
			trace, err := os.ReadFile(tracePath)
			if err != nil {
				t.Fatal(err)
			}
			if tc.code == 0 {
				want := "push hub.invalid/" + tc.project + "/docker/org/team/image:v1\n"
				if !strings.Contains(string(trace), "pull docker.io/org/team/image:v1\n") || !strings.HasSuffix(string(trace), want) {
					t.Fatalf("want source pull and push %q, got %s", want, trace)
				}
				if stats.Load()-before != 3 {
					t.Fatalf("Hub fallback did not stat all three keys: %s", trace)
				}
			} else if len(trace) != 0 || stats.Load() != before {
				t.Fatalf("rejected invocation called an external tool or Kodo: %s", trace)
			}
			if got, err := readWorkflowConfig(path); err != nil || got != cfg {
				t.Fatal("invocation changed workflow config", err)
			}
		})
	}
}

func TestWorkflowCleanup(t *testing.T) {
	const image = "nginx:alpine"
	const archive = "mirror/images/docker/nginx/alpine.tar.zst"
	keys := []string{archive, archive + ".ref", archive + ".sha256"}
	cfg := workflowConfig{
		Provider: "qiniu", AccessKey: "fake-ak", SecretKey: "fake-sk", Bucket: "test", Prefix: "mirror",
		HarborRegistry: "harbor.invalid", HarborProject: "relay",
	}
	for _, tc := range []struct {
		mode, stderr           string
		statStatus, code, puts int
		keepState              bool
	}{
		{mode: "uploaded", statStatus: 612, puts: 3},
		{mode: "keep", statStatus: 612, puts: 3, keepState: true},
		{mode: "partial", statStatus: 612, code: 1, puts: 2, keepState: true, stderr: "Kodo upload failed"},
		{mode: "failed", statStatus: 612, code: 1, puts: 1, keepState: true, stderr: "Kodo upload failed"},
		{mode: "denied", statStatus: http.StatusForbidden, code: 1, stderr: "AUTH_FAILED"},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			home := setupCompatWorkflow(t, cfg.Bucket, tc.mode)
			stats := stubCompatStat(t, cfg, archive, tc.statStatus)
			t.Chdir(home)
			writeCompatFixture(t, home, ".env", "exit 99\n")
			t.Setenv("DELETE_LOCAL_AFTER_UPLOAD", "1")
			if tc.mode == "keep" {
				t.Setenv("DELETE_LOCAL_AFTER_UPLOAD", "0")
			}
			t.Setenv("OVERWRITE", "1")
			t.Setenv("THREAD_COUNT", "4")
			t.Setenv("HARBOR_USERNAME", "")
			t.Setenv("HARBOR_PASSWORD", "")
			writeCompatFixture(t, home, "layer", "fixture layer\n")
			writeCompatFixture(t, home, "docker", `#!/bin/bash
set -e
printf '%s\n' "$*" >> "$TRACE"
case "$1" in
  save) tar -cf "$3" -C "$XFER_HOME" layer ;;
  load) if [ "$#" = 1 ]; then cat >/dev/null; fi ;;
esac
`)
			// Pass tar bytes through so the real receive path still validates the archive.
			writeCompatFixture(t, home, "zstd", `#!/bin/bash
case "$1" in
  -t) test -s "$2" ;;
  -dc) cat "${!#}" ;;
  *) cp "$4" "$6" ;;
esac
`)
			if err := writeWorkflowConfig(filepath.Join(home, "workflow.json"), cfg); err != nil {
				t.Fatal(err)
			}
			run := func(code int, stderrContains string, args ...string) {
				t.Helper()
				var out, stderr bytes.Buffer
				if got := Run(context.Background(), args, &out, &stderr); got != code || !strings.Contains(stderr.String(), stderrContains) {
					t.Fatalf("%v: exit %d, want %d and stderr containing %q: %s\n%s", args, got, code, stderrContains, out.String(), stderr.String())
				}
			}
			run(tc.code, tc.stderr, "upload", image)
			wantStats := int32(9)
			if tc.mode == "denied" {
				wantStats = 1
			}
			if stats.Load() != wantStats {
				t.Fatalf("got %d exact Stat requests, want %d", stats.Load(), wantStats)
			}

			tracePath := filepath.Join(home, "trace")
			trace, err := os.ReadFile(tracePath)
			if err != nil {
				t.Fatal(err)
			}
			var puts []string
			for _, line := range strings.Split(string(trace), "\n") {
				if key, ok := strings.CutPrefix(line, "put "); ok {
					puts = append(puts, key)
				}
			}
			if !slices.Equal(puts, keys[:tc.puts]) || strings.Contains(string(trace), "image rm ") {
				t.Fatalf("unexpected upload operations:\n%s", trace)
			}
			pull := "pull docker.io/library/" + image + "\n"
			if got := strings.Count(string(trace), pull); got != min(tc.puts, 1) {
				t.Fatalf("unexpected Docker pulls:\n%s", trace)
			}

			wantManifests := 0
			if tc.keepState {
				wantManifests = 1
			}
			manifests, err := filepath.Glob(filepath.Join(home, "workflow", "uploads", "*", "manifest.json"))
			if err != nil || len(manifests) != wantManifests {
				t.Fatalf("want %d upload state manifests, got %v: %v", wantManifests, manifests, err)
			}

			switch tc.mode {
			case "uploaded":
				run(0, "", "upload", image)
				run(0, "", "hub", image)
				after, err := os.ReadFile(tracePath)
				if err != nil || !bytes.HasPrefix(after, trace) {
					t.Fatalf("cannot read appended Hub trace: %s (%v)", after, err)
				}
				hubTrace := string(after[len(trace):])
				wantPush := "push harbor.invalid/relay/docker/" + image + "\n"
				if !strings.Contains(hubTrace, "qshell qdownload2\nload\n") || !strings.HasSuffix(hubTrace, wantPush) {
					t.Fatalf("expected Hub to download, load and push relay image:\n%s", hubTrace)
				}
				if stats.Load() != wantStats || strings.Contains(hubTrace, "pull ") || strings.Contains(hubTrace, "put ") {
					t.Fatalf("complete relay was not reused:\n%s", hubTrace)
				}
			case "partial":
				run(1, "incomplete Kodo image", "upload", image)
				after, err := os.ReadFile(tracePath)
				if err != nil || !bytes.HasPrefix(after, trace) || strings.Contains(string(after[len(trace):]), "pull ") || strings.Contains(string(after[len(trace):]), "put ") {
					t.Fatalf("partial relay must block further writes:\n%s (%v)", after, err)
				}
			}
		})
	}
}

func writeCompatFixture(t *testing.T, home, name, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(home, name), []byte(body), 0700); err != nil {
		t.Fatal(err)
	}
}

func setupCompatWorkflow(t *testing.T, bucket, mode string) string {
	t.Helper()
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("Bash compatibility backend required")
	}
	home := t.TempDir()
	t.Setenv("XFER_HOME", home)
	t.Setenv("XFER_QSHELL", filepath.Join(home, "qshell"))
	t.Setenv("PATH", home+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("TRACE", filepath.Join(home, "trace"))
	t.Setenv("DOCKER_DEFAULT_PLATFORM", "")
	t.Setenv("XFER_COMPAT_BUCKET", bucket)
	t.Setenv("XFER_COMPAT_MODE", mode)
	writeCompatFixture(t, home, "metadata", "")
	writeCompatFixture(t, home, "qshell", `#!/bin/bash
set -euo pipefail
[ "$1" = --local ]
shift
printf 'qshell %s\n' "$1" >> "$TRACE"
case "$1" in
  account) ;;
  listbucket2)
    [ "$2" = "$XFER_COMPAT_BUCKET" ]
    shift 2
    echo "[I] list status cache dir:$PWD/users/xfer-$XFER_COMPAT_BUCKET/listbucket2/cache ,you can delete it if you don't needed." >&2
    echo "[I] open output file and prepare to write:$PWD/metadata.txt" >&2
    limit=0
    while [ "$#" -gt 0 ]; do
      case "$1" in
        --show-fields) [ "$2" = Key,Hash,FileSize ] ;;
        --prefix) prefix="$2" ;;
        --max-retry) [ "$2" = 0 ] ;;
        -o) output="$2" ;;
        --limit) limit="$2"; [ "$limit" = 1 ] ;;
        --api-limit) [ "$2" = 1 ] ;;
        *) exit 2 ;;
      esac
      shift 2
    done
    LC_ALL=C sort "$XFER_HOME/metadata" |
      awk -F '\t' -v prefix="$prefix" -v limit="$limit" \
        'index($1, prefix) == 1 { print; if (limit && ++n == limit) exit }' > "$output"
    ;;
  fput)
    [ "$2" = "$XFER_COMPAT_BUCKET" ] && [ "$#" = 5 ] && [ "$5" = --silence ] || exit 2
    key="$3"
    printf 'put %s\n' "$key" >> "$TRACE"
    if [ "$XFER_COMPAT_MODE" = failed ]; then
      echo 'status code: 403'
      exit 1
    fi
    if [ "$XFER_COMPAT_MODE" = partial ] && [[ "$key" == *.ref ]]; then
      exit 0
    fi
    object="$XFER_HOME/remote/$key"
    [ ! -e "$object" ]
    mkdir -p "$(dirname "$object")"
    cp "$4" "$object"
    # The fixtures are smaller than one Kodo ETag block.
    size=$(wc -c < "$object")
    [ "$size" -lt 4194304 ]
    hash=$({ printf '\026'; openssl dgst -sha1 -binary < "$object" || exit; } | base64 | tr '/+' '_-')
    printf '%s\t%s\t%d\n' "$key" "$hash" "$size" >> "$XFER_HOME/metadata"
    printf 'File FlowInfo\nHash: %s\n' "$hash"
    ;;
  qdownload2)
    [ "$2" = "--bucket=$XFER_COMPAT_BUCKET" ]
    for arg in "$@"; do
      case "$arg" in
        --key-file=*) list="${arg#*=}" ;;
        --dest-dir=*) dest="${arg#*=}" ;;
      esac
    done
    while IFS= read -r key; do
      mkdir -p "$(dirname "$dest/$key")"
      cp "$XFER_HOME/remote/$key" "$dest/$key"
    done < "$list"
    ;;
  *) exit 2 ;;
esac
`)
	return home
}

func stubCompatStat(t *testing.T, cfg workflowConfig, archive string, status int, extra ...string) *atomic.Int32 {
	t.Helper()
	stats := new(atomic.Int32)
	want := map[string]bool{}
	for _, key := range append([]string{archive, archive + ".ref", archive + ".sha256"}, extra...) {
		want["/stat/"+base64.URLEncoding.EncodeToString([]byte(cfg.Bucket+":"+key))] = true
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-Reqid", "compat-stat-fixture")
		if r.Method == http.MethodGet && r.URL.Path == "/v4/query" &&
			r.URL.Query().Get("ak") == cfg.AccessKey && r.URL.Query().Get("bucket") == cfg.Bucket {
			fmt.Fprintf(w, `{"hosts":[{"region":"z0","ttl":1,"rs":{"domains":[%q]}}]}`, r.Host)
			return
		}
		if r.Method == http.MethodGet && want[r.URL.Path] &&
			strings.HasPrefix(r.Header.Get("Authorization"), "Qiniu "+cfg.AccessKey+":") {
			stats.Add(1)
			w.WriteHeader(status)
			fmt.Fprint(w, `{"error":"fixture object unavailable"}`)
			return
		}
		t.Errorf("unexpected Kodo request: %s %s", r.Method, r.URL)
		http.NotFound(w, r)
	}))
	t.Cleanup(server.Close)
	target, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	// Run serially and route even cached SDK region endpoints to this fixture.
	base := &http.Transport{}
	t.Cleanup(base.CloseIdleConnections)
	previous, previousSDK := http.DefaultTransport, client.DefaultClient.Client
	http.DefaultTransport = connectionTransport{target, base}
	client.DefaultClient.Client = &http.Client{Transport: http.DefaultTransport}
	t.Cleanup(func() {
		http.DefaultTransport, client.DefaultClient.Client = previous, previousSDK
	})
	return stats
}

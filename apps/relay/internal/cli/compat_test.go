package cli

import (
	"bufio"
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestWorkflowInit(t *testing.T) {
	oldEnsure := ensureQshell
	ensureQshell = func(context.Context, string) (string, error) { return "/tmp/qshell", nil }
	t.Cleanup(func() { ensureQshell = oldEnsure })
	home := t.TempDir()
	path := filepath.Join(home, "workflow.json")
	var out bytes.Buffer
	run := func(keys string) error {
		return runWorkflowWizard(context.Background(), bufio.NewReader(strings.NewReader(keys)), &out, path)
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
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("Bash compatibility backend required")
	}
	home := t.TempDir()
	t.Setenv("XFER_HOME", home)
	t.Setenv("XFER_QSHELL", filepath.Join(home, "qshell"))
	t.Setenv("PATH", home+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("TRACE", filepath.Join(home, "trace"))
	t.Setenv("HARBOR_PROJECT", "ambient-project")
	t.Setenv("HARBOR_USERNAME", "fixture-user")
	t.Setenv("HARBOR_PASSWORD", "fixture-only")
	for _, tool := range []string{"docker", "qshell"} {
		if err := os.WriteFile(filepath.Join(home, tool), []byte(`#!/bin/sh
printf '%s\n' "$*" >> "$TRACE"
`), 0700); err != nil {
			t.Fatal(err)
		}
	}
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
			cfg := workflowConfig{Provider: "qiniu", AccessKey: "fixture-ak", SecretKey: "fixture-sk", Bucket: "fixture", Prefix: "xfer", HarborRegistry: "hub.invalid", HarborProject: tc.configured}
			if err := writeWorkflowConfig(path, cfg); err != nil {
				t.Fatal(err)
			}
			tracePath := filepath.Join(home, "trace")
			if err := os.WriteFile(tracePath, nil, 0600); err != nil {
				t.Fatal(err)
			}
			var out, stderr bytes.Buffer
			if code := Run(context.Background(), tc.args, &out, &stderr); code != tc.code {
				t.Fatalf("exit %d, want %d: %s%s", code, tc.code, out.String(), stderr.String())
			}
			trace, err := os.ReadFile(tracePath)
			if err != nil {
				t.Fatal(err)
			}
			if tc.code == 0 {
				want := "push hub.invalid/" + tc.project + "/docker/org/team/image:v1\n"
				if !strings.HasSuffix(string(trace), want) {
					t.Fatalf("want push %q, got %s", want, trace)
				}
			} else if len(trace) != 0 {
				t.Fatalf("rejected invocation called an external tool: %s", trace)
			}
			if got, err := readWorkflowConfig(path); err != nil || got != cfg {
				t.Fatal("invocation changed workflow config", err)
			}
		})
	}
}

func TestWorkflowCleanup(t *testing.T) {
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("Bash compatibility backend required")
	}
	binary := filepath.Join(t.TempDir(), "xfer")
	if output, err := exec.Command("go", "build", "-o", binary, "../..").CombinedOutput(); err != nil {
		t.Fatalf("build workflow executable: %v: %s", err, output)
	}
	runCLI := func(args []string, out, stderr *bytes.Buffer) int {
		cmd := exec.Command(binary, args...)
		cmd.Stdout, cmd.Stderr = out, stderr
		if err := cmd.Run(); err != nil {
			if exit, ok := err.(*exec.ExitError); ok {
				return exit.ExitCode()
			}
			return 1
		}
		return 0
	}
	for _, tc := range []struct {
		mode         string
		code         int
		pull, remove bool
	}{{"downloaded", 0, true, true}, {"cached", 0, false, false}, {"partial", 1, true, false}, {"failed", 1, true, false}, {"keep", 0, true, false}, {"retagged", 0, true, false}} {
		t.Run(tc.mode, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("XFER_HOME", home)
			t.Setenv("TEST_MODE", tc.mode)
			t.Setenv("TRACE", filepath.Join(home, "trace"))
			t.Setenv("PATH", home+string(os.PathListSeparator)+os.Getenv("PATH"))
			write := func(name, body string) {
				t.Helper()
				if err := os.WriteFile(filepath.Join(home, name), []byte(body), 0700); err != nil {
					t.Fatal(err)
				}
			}
			t.Chdir(home)
			write(".env", "exit 99\n")
			t.Setenv("DELETE_LOCAL_AFTER_UPLOAD", "1")
			if tc.mode == "keep" {
				t.Setenv("DELETE_LOCAL_AFTER_UPLOAD", "0")
			}
			write("docker", `#!/usr/bin/env bash
case "$1 $2" in
  'image inspect')
    if [ "$3" = --format ]; then
      if [ "$TEST_MODE" = retagged ] && [ -f "$TRACE.newtag" ]; then echo sha256:new; else echo sha256:original; fi
    else
      [ "$TEST_MODE" = cached ]
    fi ;;
  'image rm') printf 'remove %s\n' "$*" >> "$TRACE" ;;
  'save -o') touch "$3" ;;
  'push harbor.invalid/relay/docker/nginx:alpine') echo harbor-ok >> "$TRACE" ;;
  *) if [ "$1" = pull ]; then echo pull >> "$TRACE"; elif [ "$1" = load ]; then if [ $# = 1 ]; then cat >/dev/null; fi; fi ;;
esac
`)
			write("qshell", `#!/usr/bin/env bash
if [ "$1" = --local ]; then shift; fi
case "$1" in
  listbucket2)
    while [ $# -gt 0 ]; do
      case "$1" in
        --prefix) shift; [ "$1" = mirror/images/docker/nginx/ ] && echo download-ok >> "$TRACE" ;;
        -o) shift; printf 'mirror/images/docker/nginx/a.bin\tFto5o-5ea0sNMlW_75VgGJCv2AcJ\t0\n' > "$1" ;;
      esac
      shift
    done ;;
  qdownload2)
    for arg in "$@"; do
      case "$arg" in
        --prefix=mirror/images/docker/nginx/) echo download-ok >> "$TRACE" ;;
        --dest-dir=*) dest="${arg#*=}"; mkdir -p "$dest/mirror/images/docker/nginx"; touch "$dest/mirror/images/docker/nginx/a.bin" ;;
      esac
    done ;;
  fput|rput)
    echo upload >> "$TRACE"
    if [ "$TEST_MODE" = failed ]; then exit 1; fi
    if [ "$TEST_MODE" = retagged ]; then touch "$TRACE.newtag"; fi
    case "$3" in mirror/images/*) echo prefix-ok >> "$TRACE" ;; esac
    if [ "$TEST_MODE" = partial ]; then exit 0; fi
    echo 'File FlowInfo'
    echo 'Hash: fixture-etag' ;;
esac
exit 0
`)
			write("tar", "#!/bin/sh\nexit 0\n")
			write("zstd", `#!/usr/bin/env bash
for arg in "$@"; do
  if [ "${output:-}" = 1 ]; then touch "$arg"; exit; fi
  if [ "$arg" = -o ]; then output=1; fi
done
exit 0
`)
			var out, stderr bytes.Buffer
			if err := writeWorkflowConfig(filepath.Join(home, "workflow.json"), workflowConfig{
				Provider: "qiniu", AccessKey: "fake-ak", SecretKey: "fake-sk", Bucket: "test", Prefix: "mirror",
				HarborRegistry: "harbor.invalid", HarborProject: "relay",
			}); err != nil {
				t.Fatal(err)
			}
			stderr.Reset()
			if code := runCLI([]string{"upload", "nginx:alpine"}, &out, &stderr); code != tc.code {
				t.Fatalf("upload %d, want %d: %s\n%s", code, tc.code, out.String(), stderr.String())
			}
			trace, err := os.ReadFile(filepath.Join(home, "trace"))
			if err != nil || bytes.Contains(trace, []byte("pull\n")) != tc.pull || bytes.Contains(trace, []byte("remove image rm --no-prune docker.io/library/nginx:alpine\n")) != tc.remove {
				t.Fatalf("unexpected trace: %s (%v)", trace, err)
			}
			if tc.mode != "failed" && !bytes.Contains(trace, []byte("prefix-ok\n")) {
				t.Fatalf("old key prefix not used: %s", trace)
			}
			if tc.mode == "cached" {
				for _, args := range [][]string{{"download", "prefix", "mirror/images/docker/nginx/", filepath.Join(home, "download here")}, {"hub", "nginx:alpine"}} {
					if code := runCLI(args, &out, &stderr); code != 0 {
						t.Fatalf("%v: exit %d: %s", args, code, stderr.String())
					}
				}
				trace, err := os.ReadFile(filepath.Join(home, "trace"))
				if err != nil || !bytes.Contains(trace, []byte("download-ok\n")) || !bytes.Contains(trace, []byte("harbor-ok\n")) {
					t.Fatalf("download prefix and Harbor target not preserved: %s, %v", trace, err)
				}
			}
		})
	}
}

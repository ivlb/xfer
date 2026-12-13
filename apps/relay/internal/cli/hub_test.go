package cli

import (
	"bytes"
	"context"
	"reflect"
	"strings"
	"testing"
)

func TestParseHubArgs(t *testing.T) {
	for _, tc := range []struct {
		name, project string
		args, want    []string
	}{
		{"default image", "", []string{"nginx:alpine"}, []string{"nginx:alpine"}},
		{"long before", "public", []string{"--project", "public", "nginx:alpine"}, []string{"nginx:alpine"}},
		{"long after", "public", []string{"nginx:alpine", "--project", "public"}, []string{"nginx:alpine"}},
		{"short before", "public", []string{"-p", "public", "nginx:alpine"}, []string{"nginx:alpine"}},
		{"short after", "public", []string{"nginx:alpine", "-p", "public"}, []string{"nginx:alpine"}},
		{"archive", "mirror", []string{"./some path/image.tar.zst", "-p", "mirror"}, []string{"./some path/image.tar.zst"}},
		{"list", "team.dev_1-prod", []string{"--project", "team.dev_1-prod", "@some list.txt"}, []string{"@some list.txt"}},
		{"pull", "public", []string{"pull", "-p", "public", "org/team/tool:RC_2"}, []string{"pull", "org/team/tool:RC_2"}},
		{"login", "", []string{"login"}, []string{"login"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			project, args, err := parseHubArgs(tc.args)
			if err != nil || project != tc.project || !reflect.DeepEqual(args, tc.want) {
				t.Fatalf("got project=%q args=%q err=%v", project, args, err)
			}
		})
	}
}

func TestHubInvalidArgsDoNotPrepareTools(t *testing.T) {
	oldEnsure := ensureQshell
	ensureQshell = func(context.Context, string) (string, error) {
		t.Fatal("invalid arguments prepared qshell")
		return "", nil
	}
	t.Cleanup(func() { ensureQshell = oldEnsure })
	t.Setenv("XFER_HOME", t.TempDir()) // No config: argument validation must still run first.
	invalid := [][]string{
		nil, {""}, {"-p"}, {"--project"}, {"--project", "public"},
		{"nginx:alpine", "-p"}, {"nginx:alpine", "--bogus"},
		{"nginx:alpine", "redis:7"}, {"pull"}, {"pull", "nginx:alpine", "extra"},
		{"login", "nginx:alpine"}, {"login", "-p", "public"},
		{"--project", "public", "nginx:alpine", "-p", "public"},
		{"-p", "mirror", "nginx:alpine", "--project", "public"},
		{"--project=public", "nginx:alpine"}, {"-ppublic", "nginx:alpine"},
	}
	for _, project := range []string{"", " ", "Public", ".", "..", "../public", "public/private", "public\\private", "pub..lic", "public-", "-public", "public:tag", "pub*", "$(touch PWNED)", "public;echo bad", "pub\nlic", "公開", strings.Repeat("a", 256)} {
		invalid = append(invalid, []string{"nginx:alpine", "--project", project})
	}
	for _, args := range invalid {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			var out, stderr bytes.Buffer
			if code := Run(context.Background(), append([]string{"hub"}, args...), &out, &stderr); code != 2 {
				t.Fatalf("exit %d: %s%s", code, out.String(), stderr.String())
			}
			if strings.Contains(stderr.String(), "全局配置") {
				t.Fatal("invalid arguments reached config loading")
			}
		})
	}
}

func TestHubProjectNames(t *testing.T) {
	for _, project := range []string{"a", "public", "mirror", "team.dev_1-prod", strings.Repeat("a", 255)} {
		if !validHubProject(project) {
			t.Fatalf("valid project rejected: %q", project)
		}
	}
	for _, project := range []string{"", "-public", "public_", "public..team", "public/team", "PUBLIC", strings.Repeat("a", 256)} {
		if validHubProject(project) {
			t.Fatalf("invalid project accepted: %q", project)
		}
	}
}

func TestHarborCommandRejectedBeforeConfig(t *testing.T) {
	t.Setenv("XFER_HOME", "invalid-relative-home")
	for _, args := range [][]string{{"harbor"}, {"harbor", "org/tool:v2"}, {"harbor", "--help"}, {"harbor", "--bogus"}} {
		var out, stderr bytes.Buffer
		if code := Run(context.Background(), args, &out, &stderr); code != 2 ||
			!strings.Contains(stderr.String(), `unknown command "harbor"`) {
			t.Fatalf("%q: exit %d: %s%s", args, code, out.String(), stderr.String())
		}
	}
	for _, args := range [][]string{{"help"}, {"hub", "--help"}} {
		var out, stderr bytes.Buffer
		if code := Run(context.Background(), args, &out, &stderr); code != 0 ||
			strings.Contains(out.String(), "xfer harbor") {
			t.Fatalf("%q: exit %d: %s%s", args, code, out.String(), stderr.String())
		}
	}
}

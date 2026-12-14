package config

import (
	"errors"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

func TestDestinationPathModes(t *testing.T) {
	dest := Destination{Target: "tcr", StripPrefix: "public/", Prefix: "ovlb/", PathMode: PathDotFlatten, CollisionPolicy: CollisionLastWriteWins}
	policy := Policy{ID: "copy", Enabled: true, Source: "hub", Repositories: []string{"public/**"}, Destinations: []Destination{dest}}
	cfg := &Config{Version: 1, Policies: []Policy{policy}}
	for _, tt := range []struct{ source, target string }{
		{"public/xxx", "ovlb/xxx"}, {"public/user/xxx", "ovlb/user.xxx"},
		{"public/user.xxx", "ovlb/user.xxx"}, {"public/team/app/xxx", "ovlb/team.app.xxx"},
		{"public/../xxx", ""}, {"public/", ""}, {"public/" + strings.Repeat("x", 249), ""},
	} {
		matches, err := Matches(cfg, "hub", tt.source, "Build-A.1")
		if tt.target == "" {
			if err == nil {
				t.Fatalf("accepted invalid mapping %q", tt.source)
			}
		} else if err != nil || len(matches) != 1 || matches[0].Repository != tt.target || !matches[0].LastWriteWins {
			t.Fatalf("mapping %q: %+v %v", tt.source, matches, err)
		}
	}
	nondefault := Revision(cfg)
	cfg.Policies[0].Destinations[0].PathMode, cfg.Policies[0].Destinations[0].CollisionPolicy = "", ""
	legacy := Revision(cfg)
	cfg.Policies[0].Destinations[0].PathMode, cfg.Policies[0].Destinations[0].CollisionPolicy = PathPreserve, CollisionConflict
	if legacy != Revision(cfg) || legacy == nondefault {
		t.Fatal("incorrect default or opt-in revision")
	}
}

func TestDestinationCollisionPolicy(t *testing.T) {
	flat := Destination{Target: "tcr", StripPrefix: "public/", Prefix: "ovlb/", PathMode: PathDotFlatten, CollisionPolicy: CollisionLastWriteWins}
	a := Policy{Enabled: true, Source: "hub", Repositories: []string{"public/user/xxx"}, Destinations: []Destination{flat}}
	b := a
	b.Repositories = []string{"public/user.xxx"}
	cfg := &Config{Policies: []Policy{a, b}}
	if err := validateKnownMappings(cfg); err != nil {
		t.Fatal(err)
	}
	conflict := flat
	conflict.CollisionPolicy = CollisionConflict
	cfg.Policies[1].Destinations = []Destination{conflict}
	if err := validateKnownMappings(cfg); err == nil {
		t.Fatal("accepted mixed collision policies")
	}
	cfg.Policies[1].Repositories = []string{"public/**"}
	if err := validateKnownMappings(cfg); err == nil {
		t.Fatal("accepted overlapping wildcard collision policies")
	}
	if _, err := Matches(cfg, "hub", "public/user/xxx", "stable"); !errors.Is(err, ErrMixedCollisionPolicies) {
		t.Fatalf("concrete match: %v", err)
	}
	cfg.Policies[0].Destinations = []Destination{conflict}
	cfg.Policies[1].Repositories = b.Repositories
	if err := validateKnownMappings(cfg); err == nil {
		t.Fatal("accepted default-policy collision")
	}
}

func TestDestinationYAMLEnums(t *testing.T) {
	for _, tt := range []struct {
		field, value string
		ok           bool
	}{
		{"PATH_MODE", "preserve", true}, {"PATH_MODE", "dot_flatten", true},
		{"COLLISION_POLICY", "last_write_wins", true}, {"COLLISION_POLICY", "conflict", true},
		{"PATH_MODE", "''", false}, {"PATH_MODE", "42", false},
		{"COLLISION_POLICY", "''", false}, {"COLLISION_POLICY", "private-fixture", false},
	} {
		var doc yaml.Node
		input := "POLICIES: [{DESTINATIONS: [{" + tt.field + ": " + tt.value + "}]}]"
		if err := yaml.Unmarshal([]byte(input), &doc); err != nil {
			t.Fatal(err)
		}
		err := checkDestinationFields(doc.Content[0])
		if (err == nil) != tt.ok || (err != nil && (!strings.Contains(err.Error(), tt.field) || strings.Contains(err.Error(), "private-fixture"))) {
			t.Fatalf("%s %s: %v", tt.field, tt.value, err)
		}
	}
}

func TestDestinationLastWriteWinsRepositoryScope(t *testing.T) {
	for _, tt := range []struct {
		pattern, strip, mode, repository string
		want                             bool
	}{
		{"public/user/xxx", "public/", PathDotFlatten, "ovlb/user.xxx", true},
		{"public/user/xxx", "public/", PathDotFlatten, "ovlb/unrelated", false},
		{"public/team/**", "public/", PathDotFlatten, "ovlb/team", true},
		{"public/team/**", "public/", PathDotFlatten, "ovlb/team.app", true},
		{"public/team/**", "public/", PathDotFlatten, "ovlb/team/app", false},
		{"public/team/**", "public/", PathDotFlatten, "ovlb/unrelated", false},
		{"*/team/**", "public/", PathDotFlatten, "ovlb/team.app", true},
		{"public/team/**", "public/", PathPreserve, "ovlb/team/app", true},
		{"public/team/**", "public/", PathPreserve, "ovlb/unrelated", false},
	} {
		cfg := &Config{Policies: []Policy{{Enabled: true, Repositories: []string{tt.pattern},
			Include: []string{"only-one-tag"}, Destinations: []Destination{{Target: "target",
				StripPrefix: tt.strip, Prefix: "ovlb/", PathMode: tt.mode, CollisionPolicy: CollisionLastWriteWins}}}}}
		if got := MayMapLastWriteWinsRepository(cfg, "target", tt.repository); got != tt.want {
			t.Errorf("%s maps %q to %q: got %v, want %v", tt.mode, tt.pattern, tt.repository, got, tt.want)
		}
		if MayMapLastWriteWinsRepository(cfg, "other-target", tt.repository) {
			t.Errorf("repository %q matched an unrelated target", tt.repository)
		}
	}
}

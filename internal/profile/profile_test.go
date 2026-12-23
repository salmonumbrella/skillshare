package profile

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func section(t *testing.T, text string) *yaml.Node {
	t.Helper()
	var wrapper struct {
		Profiles yaml.Node `yaml:"profiles"`
	}
	if err := yaml.Unmarshal([]byte(text), &wrapper); err != nil {
		t.Fatal(err)
	}
	return &wrapper.Profiles
}

func TestParseSelectionAndValidation(t *testing.T) {
	n := section(t, `profiles:
  all: {}
  empty: {skills: {}}
  nullskills: {skills: null}
  blank: {skills: {include: [" ", ""]}}
  inert: {skills: {include: [], exclude: [old]}}
  selected: {skills: {include: ["team__*"], exclude: ["*__old"]}}
  invalid: {skills: {exclude: [old]}}
  invalidglob: {skills: {include: ["["]}}
  future: {future_key: true}
`)
	c := Parse(n)
	for _, tc := range []struct {
		name, skill string
		want        bool
	}{
		{"all", "anything", true}, {"empty", "anything", false}, {"nullskills", "anything", false},
		{"blank", "anything", false}, {"inert", "old", false},
		{"selected", "team__new", true}, {"selected", "team__old", false},
	} {
		d := c.Definitions[tc.name]
		if !d.Usable || d.Selects(tc.skill) != tc.want {
			t.Errorf("%s selects %s: %+v, want %v", tc.name, tc.skill, d, tc.want)
		}
	}
	for _, name := range []string{"invalid", "invalidglob", "future"} {
		if d := c.Definitions[name]; d.Usable || d.Reason == "" {
			t.Errorf("%s should be unusable: %+v", name, d)
		}
	}
	if !strings.Contains(c.Definitions["invalid"].Reason, `include: ["*"]`) {
		t.Fatal(c.Definitions["invalid"].Reason)
	}
	for _, name := range []string{"none", "Bad", strings.Repeat("x", 65), ""} {
		if ValidateName(name) == nil {
			t.Errorf("name %q accepted", name)
		}
	}
	if ValidateName("team_1-dev") != nil {
		t.Fatal("valid profile name rejected")
	}
}

func TestMutatePreservesUnrelatedYAML(t *testing.T) {
	original := section(t, "profiles:\n  future: # keep this\n    unknown: value\n  work:\n    description: before\n    skills: {include: [old], exclude: [blocked]}\n")
	desc := "after"
	next, change, err := Mutate(original, "work", Mutation{Op: "edit", Name: "work", Description: &desc, AddInclude: []string{"new"}})
	if err != nil || !change.Changed || !change.NeedsSync {
		t.Fatalf("edit: %+v, %v", change, err)
	}
	data, err := yaml.Marshal(next)
	if err != nil || !strings.Contains(string(data), "keep this") || !strings.Contains(string(data), "unknown: value") || !strings.Contains(string(data), "blocked") {
		t.Fatalf("unrelated content lost: %s (%v)", data, err)
	}
	if Parse(original).Definitions["work"].Description != "before" {
		t.Fatal("mutation changed original node")
	}
	renamed, change, err := Mutate(next, "work", Mutation{Op: "rename", Name: "work", NewName: "focus"})
	if err != nil || change.Active != "focus" || !Parse(renamed).Definitions["focus"].Selects("new") {
		t.Fatalf("rename: %+v, %v", change, err)
	}
	if _, _, err := Mutate(renamed, "focus", Mutation{Op: "delete", Name: "focus"}); err == nil {
		t.Fatal("active deletion accepted")
	}
	if _, _, err := Mutate(renamed, "focus", Mutation{Op: "create", Name: "focus"}); err == nil {
		t.Fatal("duplicate creation accepted")
	}
	created, _, err := Mutate(renamed, "focus", Mutation{Op: "create", Name: "empty"})
	if err != nil || Parse(created).Definitions["empty"].Selects("anything") {
		t.Fatalf("empty creation: %v", err)
	}
}

func TestPreview(t *testing.T) {
	d := Parse(section(t, `profiles:
  work: {skills: {include: ["team__*", missing], exclude: ["*__old"]}}
`)).Definitions["work"]
	p, err := Preview(d, []string{"team__new", "team__old", "other"})
	if err != nil || len(p.Selected) != 1 || p.Selected[0] != "team__new" || len(p.Unmatched) != 1 || p.Unmatched[0] != "missing" {
		t.Fatalf("preview = %+v, %v", p, err)
	}
	empty := Parse(section(t, `profiles: {work: {skills: {include: [], exclude: [old]}}}`)).Definitions["work"]
	p, err = Preview(empty, []string{"old"})
	if err != nil || len(p.InertExcludes) != 1 || p.InertExcludes[0] != "old" {
		t.Fatalf("inert excludes = %+v, %v", p, err)
	}

	defs := Parse(section(t, `profiles:
  base: {skills: {include: [typo-*]}}
  work: {extends: [base]}
  leaf: {extends: [work, base], skills: {include: [typo-*, other-*]}}
`)).Definitions
	for name, want := range map[string][]string{"work": {"typo-*"}, "leaf": {"typo-*", "other-*"}} {
		if p, err := Preview(defs[name], []string{"alpha"}); err != nil || !slices.Equal(p.Unmatched, want) {
			t.Errorf("%s: unmatched %v, %v", name, p.Unmatched, err)
		}
	}
}

func TestMutate_AddRemoveSkills(t *testing.T) {
	for _, tc := range []struct {
		name, before, op, after, result, blocked string
	}{
		{"pass-through add", `{}`, "add-skills", `{}`, "already-in", ""},
		{"pass-through remove", `{}`, "remove-skills", `{skills: {include: ['*'], exclude: [x]}}`, "removed", ""},
		{"last include", `{skills: {include: [x], exclude: [y, "z-*"]}}`, "remove-skills", `{skills: {include: [], exclude: [y, "z-*"]}}`, "removed", ""},
		{"empty include blocked", `{skills: {include: [], exclude: ["x*"]}}`, "add-skills", "", "", "x*"},
		{"empty skills", `{skills: {}}`, "add-skills", `{skills: {include: [x]}}`, "added", ""},
		{"null skills", `{skills: null}`, "add-skills", `{skills: {include: [x]}}`, "added", ""},
		{"blank include add", `{skills: {include: ["", " "]}}`, "add-skills", `{skills: {include: ["", " ", x]}}`, "added", ""},
		{"blank include remove", `{skills: {include: ["", " "]}}`, "remove-skills", `{skills: {include: ["", " "]}}`, "not-in", ""},
		{"exact exclude", `{skills: {include: [], exclude: [x, y]}}`, "add-skills", `{skills: {include: [x], exclude: [y]}}`, "added", ""},
		{"included but excluded", `{skills: {include: ["*"], exclude: [x]}}`, "add-skills", `{skills: {include: ["*"], exclude: []}}`, "added", ""},
		{"normalized exact exclude", `{skills: {include: ["*"], exclude: [" x "]}}`, "add-skills", `{skills: {include: ["*"], exclude: []}}`, "added", ""},
		{"already selected", `{skills: {include: ["*"]}}`, "add-skills", `{skills: {include: ["*"]}}`, "already-in", ""},
		{"not selected", `{skills: {include: [y]}}`, "remove-skills", `{skills: {include: [y]}}`, "not-in", ""},
		{"glob include", `{skills: {include: ["*"]}}`, "remove-skills", `{skills: {include: ["*"], exclude: [x]}}`, "removed", ""},
		{"exact and glob include", `{skills: {include: [x, "*"]}}`, "remove-skills", `{skills: {include: ["*"], exclude: [x]}}`, "removed", ""},
		{"normalized exact include", `{skills: {include: [" x "]}}`, "remove-skills", `{skills: {include: []}}`, "removed", ""},
		{"exact and glob exclude", `{skills: {include: ["*"], exclude: [x, "x*"]}}`, "add-skills", "", "", "x*"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			original := section(t, "profiles: {work: "+tc.before+"}")
			before, err := yaml.Marshal(original)
			if err != nil {
				t.Fatal(err)
			}
			for _, active := range []string{"work", "other"} {
				next, change, err := Mutate(original, active, Mutation{Op: tc.op, Name: "work", Skills: []string{"x"}})
				if tc.blocked != "" {
					var blocked *BlockedError
					if !errors.As(err, &blocked) || blocked.Profile != "work" || blocked.Skill != "x" || blocked.Pattern != tc.blocked || !strings.Contains(err.Error(), tc.blocked) {
						t.Fatalf("blocked add = %v, want pattern %q", err, tc.blocked)
					}
					if next != nil || change.Changed || change.NeedsSync || len(change.Skills) != 0 || change.Active != active {
						t.Fatalf("blocked add returned a change: %+v", change)
					}
				} else {
					if err != nil {
						t.Fatal(err)
					}
					want := section(t, "profiles: {work: "+tc.after+"}")
					if !equalNodes(next, want) {
						got, _ := yaml.Marshal(next)
						t.Fatalf("result = %s, want %s", got, tc.after)
					}
					changed := tc.result == "added" || tc.result == "removed"
					if change.Changed != changed || change.NeedsSync != (changed && active == "work") || change.Active != active || !slices.Equal(change.Skills, []SkillResult{{Name: "x", Result: tc.result}}) {
						t.Fatalf("change = %+v", change)
					}
					d := Parse(next).Definitions["work"]
					if !d.Usable || d.Selects("x") != (tc.op == "add-skills") {
						t.Fatalf("membership after %s: %+v", tc.op, d)
					}
					if tc.name == "pass-through remove" && !d.Selects("other__skill") {
						t.Fatal("removing x stopped selecting other skills")
					}
				}
				after, err := yaml.Marshal(original)
				if err != nil || string(after) != string(before) {
					t.Fatal("mutation changed the input node")
				}
			}
		})
	}
}

func TestMutate_AddSkillsBatchAtomic(t *testing.T) {
	for _, names := range [][]string{{"x", "z-new"}, {"z-new", "x"}} {
		original := section(t, `profiles: {work: {skills: {include: [], exclude: [x, "z-*"]}}}`)
		before, err := yaml.Marshal(original)
		if err != nil {
			t.Fatal(err)
		}
		next, change, err := Mutate(original, "work", Mutation{Op: "add-skills", Name: "work", Skills: names})
		var blocked *BlockedError
		if !errors.As(err, &blocked) || blocked.Profile != "work" || blocked.Skill != "z-new" || blocked.Pattern != "z-*" || !strings.Contains(err.Error(), "z-*") {
			t.Fatalf("batch refusal = %v", err)
		}
		if next != nil || change.Changed || change.NeedsSync || len(change.Skills) != 0 {
			t.Fatalf("batch partially applied: %+v", change)
		}
		after, err := yaml.Marshal(original)
		if err != nil || string(after) != string(before) {
			t.Fatal("batch refusal changed the input node")
		}
	}
}

func TestMutate_SkillsPreserveYAMLAndBatchResults(t *testing.T) {
	original := section(t, `profiles:
  future: # keep this profile
    unknown: value
  work:
    description: keep description
    skills:
      include: # keep includes
        - "team__*" # keep glob
      exclude: [other] # keep excludes
`)
	next, change, err := Mutate(original, "work", Mutation{Op: "add-skills", Name: "work", Skills: []string{"team__new", "x", "x"}})
	want := []SkillResult{{Name: "team__new", Result: "already-in"}, {Name: "x", Result: "added"}, {Name: "x", Result: "already-in"}}
	if err != nil || !change.Changed || !change.NeedsSync || !slices.Equal(change.Skills, want) {
		t.Fatalf("batch add = %+v, %v", change, err)
	}
	next, change, err = Mutate(next, "work", Mutation{Op: "remove-skills", Name: "work", Skills: []string{"x", "team__new", "x"}})
	want = []SkillResult{{Name: "x", Result: "removed"}, {Name: "team__new", Result: "removed"}, {Name: "x", Result: "not-in"}}
	if err != nil || !change.Changed || !change.NeedsSync || !slices.Equal(change.Skills, want) {
		t.Fatalf("batch remove = %+v, %v", change, err)
	}
	data, err := yaml.Marshal(next)
	if err != nil {
		t.Fatal(err)
	}
	for _, kept := range []string{"keep this profile", "unknown: value", "keep description", "keep includes", "keep glob", "keep excludes", "team__*", "other"} {
		if !strings.Contains(string(data), kept) {
			t.Errorf("lost %q in %s", kept, data)
		}
	}
	d := Parse(next).Definitions["work"]
	if !d.Usable || d.Selects("x") || d.Selects("team__new") || !d.Selects("team__kept") {
		t.Fatalf("batch membership = %+v", d)
	}
}

func TestMutateDeletesUnusableProfile(t *testing.T) {
	n := section(t, `profiles:
  left: {extends: [right]}
  right: {extends: [left]}
`)
	if _, _, err := Mutate(n, "", Mutation{Op: "delete", Name: "left"}); err != nil {
		t.Fatal(err)
	}
	var original yaml.Node
	if err := yaml.Unmarshal([]byte(`broken:
  skills:
    include: ["["]
`), &original); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Mutate(original.Content[0], "", Mutation{Op: "delete", Name: "broken"}); err != nil {
		t.Fatalf("delete unusable profile: %v", err)
	}
}

func TestProfileInheritance(t *testing.T) {
	n := section(t, `profiles:
  child: {extends: [silent, left, right], skills: {include: [local, restored], exclude: [old]}}
  left: {extends: [base], skills: {include: [shared]}}
  right: {extends: [base], skills: {include: [shared, extra]}}
  base: {skills: {include: [core, old, restored], exclude: [restored]}}
  silent: {}
  narrow: {extends: [silent], skills: {include: [local]}}
  wide: {extends: [silent], skills: {exclude: [old]}}
  leaf: {extends: [wide], skills: {include: [local]}}
  inherited: {extends: [base], skills: {exclude: [old]}}
`)
	c := Parse(n)
	p, err := Preview(c.Definitions["child"], []string{"core", "old", "local", "restored", "shared", "extra", "other"})
	if err != nil || !slices.Equal(p.Selected, []string{"core", "local", "restored", "shared", "extra"}) || len(p.Origins) != 3 || p.Origins["core"] != "base" || p.Origins["shared"] != "left" || p.Origins["extra"] != "right" {
		t.Fatal(p, err)
	}
	if c.Definitions["narrow"].Selects("other") || !c.Definitions["wide"].Selects("other") || c.Definitions["wide"].Selects("old") {
		t.Fatal(c)
	}
	p, err = Preview(c.Definitions["leaf"], []string{"local", "old", "other"})
	if err != nil || !slices.Equal(p.Selected, []string{"local", "other"}) || len(p.Origins) != 1 || p.Origins["other"] != "wide" {
		t.Fatal(p, err)
	}
	p, err = Preview(c.Definitions["inherited"], []string{"core", "old"})
	if err != nil || len(p.InertExcludes) != 0 || !slices.Equal(p.Selected, []string{"core"}) {
		t.Fatal(p, err)
	}
}

func TestProfileBrokenBases(t *testing.T) {
	for _, raw := range []string{"", "base: {extends: [child]}", "base: {skills: {include: [1]}}", "base: {extends: [base]}"} {
		n := section(t, "profiles:\n  child: {extends: [base]}\n  "+raw+"\n")
		if d := Parse(n).Definitions["child"]; d.Usable || !strings.Contains(d.Reason, "base") || (raw == "" && !strings.Contains(d.Reason, "does not exist")) || ValidateSection(n) == nil {
			t.Fatal(d)
		}
	}
	n := section(t, "profiles: {child: {extends: [base]}, base: {future: {}}}")
	if Parse(n).Definitions["child"].Usable || ValidateSection(n) != nil {
		t.Fatal(Parse(n))
	}
}

func TestProfileBaseMutations(t *testing.T) {
	n := section(t, "profiles: {base: {skills: {include: [a,b]}}, child: {extends: [base]}, leaf: {extends: [child]}}")
	n, _, err := Mutate(n, "leaf", Mutation{Op: "rename", Name: "base", NewName: "new"})
	if err != nil || !Parse(n).Definitions["leaf"].Selects("a") {
		t.Fatal(err)
	}
	n, ch, err := Mutate(n, "leaf", Mutation{Op: "edit", Name: "new", AddInclude: []string{"c"}})
	if err != nil || !ch.NeedsSync || !Parse(n).Definitions["leaf"].Selects("c") {
		t.Fatal(ch, err)
	}
	n, ch, err = Mutate(n, "leaf", Mutation{Op: "remove-skills", Name: "child", Skills: []string{"a"}})
	if err != nil || !ch.NeedsSync {
		t.Fatal(ch, err)
	}
	d := Parse(n).Definitions["child"]
	if d.Skills.IncludePresent || d.Selects("a") || !d.Selects("b") || d.Selects("other") {
		t.Fatal(d)
	}
}

func TestMutateRemoveAbsentPattern(t *testing.T) {
	n := section(t, `profiles:
  all: {}
  wide: {extends: [all]}
  middle: {extends: [all]}
  filtered: {extends: [all], skills: {exclude: [old]}}
`)
	for _, m := range []Mutation{
		{Op: "edit", Name: "wide", RemoveInclude: []string{"missing"}},
		{Op: "edit", Name: "middle", RemoveExclude: []string{"missing"}},
		{Op: "edit", Name: "all", RemoveInclude: []string{"missing"}},
		{Op: "edit", Name: "filtered", RemoveInclude: []string{"missing"}},
	} {
		next, change, err := Mutate(n, "", m)
		if err != nil || change.Changed || !equalNodes(n, next) {
			t.Errorf("%s: removing absent pattern changed YAML: %+v, %v", m.Name, change, err)
		}
	}
}

func TestDeleteBaseOfUnknownChild(t *testing.T) {
	n := section(t, "profiles: {base: {}, server: {extends: [base], future: true}, laptop: {extends: [base]}}")
	if _, _, err := Mutate(n, "", Mutation{Op: "delete", Name: "base"}); err == nil || err.Error() != `cannot delete profile "base": extended by laptop, server` {
		t.Fatal(err)
	}
}

func TestProfileKinds(t *testing.T) {
	c := Parse(section(t, `profiles:
  base: {mcp: {include: [one, missing]}, hooks: {include: [two]}, plugins: {include: [three]}}
  child: {extends: [base], mcp: {include: [missing, two]}, hooks: {exclude: [two]}}
  broken: {plugins: {exclude: [one]}}
`))
	d := c.Definitions["child"]
	if !d.Selects("anything") || c.Definitions["broken"].Usable {
		t.Fatal(c)
	}
	for kind, want := range map[string][]string{"mcp": {"one", "two"}, "hooks": {}, "plugins": {"three"}} {
		p, err := d.Preview(kind, []string{"one", "two", "three"})
		if err != nil || !slices.Equal(p.Selected, want) || kind == "mcp" && (p.Origins["one"] != "base" || !slices.Equal(p.Unmatched, []string{"missing"})) || kind == "plugins" && p.Origins["three"] != "base" {
			t.Fatal(kind, p, err)
		}
	}
}

func TestRemoveSkillsSilentBase(t *testing.T) {
	n := section(t, "profiles: {servers: {mcp: {include: [x]}}, base: {extends: [servers]}, child: {extends: [base], skills: {include: [a]}}}")
	for name, child := range map[string]string{"servers": "base", "base": "child"} {
		_, _, err := Mutate(n, "", Mutation{Op: "remove-skills", Name: name, Skills: []string{"a"}})
		if err == nil || !strings.Contains(err.Error(), child) || !strings.Contains(err.Error(), "skills list") {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func overlappingProfiles(kind string, depth int, paired bool) Definition {
	sel := &SkillSelection{Include: []string{"missing"}, IncludePresent: true}
	a := Definition{Name: "root", Usable: true}
	if kind == "skills" {
		a.Skills = sel
	} else {
		a.other = map[string]*SkillSelection{kind: sel}
	}
	b := a
	for i := 0; i < depth; i++ {
		next := Definition{Name: fmt.Sprintf("a%d", i), Usable: true, bases: map[string][]Definition{kind: {a, b}}, Extends: []string{a.Name, b.Name}}
		if paired {
			b = next
			b.Name = fmt.Sprintf("b%d", i)
		} else {
			b = a
		}
		a = next
	}
	return a
}

func TestPreviewOverlappingProfiles(t *testing.T) {
	for _, kind := range []string{"skills", "mcp"} {
		for _, paired := range []bool{true, false} {
			p, err := overlappingProfiles(kind, 60, paired).Preview(kind, []string{"other"})
			if err != nil || len(p.Selected) != 0 || !slices.Equal(p.Unmatched, []string{"missing"}) {
				t.Fatal(kind, paired, p, err)
			}
		}
	}
}

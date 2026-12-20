package mcp

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/pelletier/go-toml/v2"
	"gopkg.in/yaml.v3"
)

func TestArgsByAgentSyncLifecycle(t *testing.T) {
	s := testService(t)
	base := "mcp:\n  targets: [codex, kiro]\n  servers:\n    context-mode:\n      command: node\n      args: [server.mjs, --agent, codex]\n"
	write := func(value string) {
		t.Helper()
		if err := os.WriteFile(s.ConfigPath, []byte(value), 0600); err != nil {
			t.Fatal(err)
		}
	}
	apply := func() *Plan {
		t.Helper()
		p, err := s.Preview()
		if err != nil || p.Blocked {
			t.Fatalf("preview: %+v %v", p, err)
		}
		if _, err := s.Apply(p.Revision); err != nil {
			t.Fatal(err)
		}
		return p
	}
	read := func(path string) string {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(s.Home, path))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	checkArgs := func(codex, kiro []string) {
		t.Helper()
		var c struct {
			Servers map[string]struct {
				Args []string `toml:"args"`
			} `toml:"mcp_servers"`
		}
		if err := toml.Unmarshal([]byte(read(".codex/config.toml")), &c); err != nil {
			t.Fatal(err)
		}
		var k struct {
			Servers map[string]struct {
				Args []string `json:"args"`
			} `json:"mcpServers"`
		}
		if err := json.Unmarshal([]byte(read(".kiro/settings/mcp.json")), &k); err != nil {
			t.Fatal(err)
		}
		if got, ok := c.Servers["context-mode"]; !ok || !reflect.DeepEqual(got.Args, codex) {
			t.Fatalf("codex server: %+v", c.Servers)
		}
		if got, ok := k.Servers["context-mode"]; !ok || len(got.Args) != len(kiro) || (len(kiro) > 0 && !reflect.DeepEqual(got.Args, kiro)) {
			t.Fatalf("kiro server: %+v", k.Servers)
		}
	}
	write(base + "      argsByAgent:\n        kiro: [server.mjs, --agent, kiro]\n")
	apply()
	codex := read(".codex/config.toml")
	checkArgs([]string{"server.mjs", "--agent", "codex"}, []string{"server.mjs", "--agent", "kiro"})
	for _, c := range apply().Changes {
		if c.Action != "unchanged" {
			t.Fatalf("not idempotent: %+v", c)
		}
	}
	write(base + "      argsByAgent:\n        kiro: []\n")
	apply()
	checkArgs([]string{"server.mjs", "--agent", "codex"}, []string{})

	write(base)
	apply()
	if got := read(".codex/config.toml"); got != codex {
		t.Fatalf("codex changed: %s", got)
	}
	checkArgs([]string{"server.mjs", "--agent", "codex"}, []string{"server.mjs", "--agent", "codex"})
}

func TestArgsByAgentRenderAndValidate(t *testing.T) {
	s := Server{Command: "node", Args: []string{"default"}, ArgsByAgent: map[string][]string{"kiro": {}, "opencode": {"override"}, "pi": {"pi"}}}
	for _, target := range []string{"kiro", "opencode", "pi", "codex"} {
		got, err := Render(target, s)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := json.Marshal(got)
		text := string(b)
		switch target {
		case "kiro":
			if strings.Contains(text, "default") {
				t.Errorf("empty override: %s", text)
			}
		case "opencode":
			if !strings.Contains(text, "override") || strings.Contains(text, "default") {
				t.Errorf("opencode: %s", text)
			}
		case "pi":
			if !strings.Contains(text, `"pi"`) {
				t.Errorf("pi: %s", text)
			}
		case "codex":
			if !strings.Contains(text, "default") {
				t.Errorf("default: %s", text)
			}
		}
	}
	if !reflect.DeepEqual(s.Args, []string{"default"}) {
		t.Fatal("render mutated original")
	}
	for _, bad := range []Server{
		{Command: "x", ArgsByAgent: map[string][]string{"unknown": {"x"}}},
		{Command: "x", ArgsByAgent: map[string][]string{"kiro": {"${SECRET}"}}},
		{URL: "https://example.com", ArgsByAgent: map[string][]string{}},
		{Disabled: true, ArgsByAgent: map[string][]string{"kiro": {}}},
	} {
		if bad.Validate("test") == nil {
			t.Errorf("accepted %+v", bad)
		}
	}
}

func TestArgsByAgentSourceTypesAndRoundTrip(t *testing.T) {
	for _, value := range []string{"null", "[]", "{kiro: null}", "{kiro: [null]}", "{kiro: [[nested]]}", "{kiro: [{nested: value}]}", "{kiro: value}"} {
		t.Run(value, func(t *testing.T) {
			var node yaml.Node
			if err := yaml.Unmarshal([]byte("test: {command: node, argsByAgent: "+value+"}"), &node); err != nil {
				t.Fatal(err)
			}
			if _, err := ParseServers(&node); err == nil {
				t.Fatalf("YAML accepted %s", value)
			}
		})
	}
	for _, value := range []string{`null`, `[]`, `{"kiro":null}`, `{"kiro":[null]}`, `{"kiro":[1]}`, `{"kiro":"x"}`} {
		var server Server
		if err := json.Unmarshal([]byte(`{"command":"node","argsByAgent":`+value+`}`), &server); err == nil {
			t.Errorf("JSON accepted %s", value)
		}
	}
	var server Server
	if err := json.Unmarshal([]byte(`{"command":"node","argsByAgent":{"kiro":[]}}`), &server); err != nil {
		t.Fatal(err)
	}
	data, err := yaml.Marshal(server)
	if err != nil {
		t.Fatal(err)
	}
	var node yaml.Node
	if err := yaml.Unmarshal(append([]byte("test:\n"), indentYAML(data)...), &node); err != nil {
		t.Fatal(err)
	}
	got, err := ParseServers(&node)
	if err != nil || got["test"].ArgsByAgent["kiro"] == nil {
		t.Fatalf("empty list lost: %s %+v %v", data, got, err)
	}
}

func TestArgsByAgentYAMLLiteralParity(t *testing.T) {
	var node yaml.Node
	if err := yaml.Unmarshal([]byte("test: {command: node, args: [123, 2020-01-01, true], argsByAgent: {kiro: [123, 2020-01-01, true]}}"), &node); err != nil {
		t.Fatal(err)
	}
	got, err := ParseServers(&node)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got["test"].Args, []string{"123", "2020-01-01", "true"}) || !reflect.DeepEqual(got["test"].Args, got["test"].ArgsByAgent["kiro"]) {
		t.Fatalf("unexpected args: %+v", got["test"])
	}
}

func indentYAML(data []byte) []byte {
	return []byte("  " + strings.ReplaceAll(strings.TrimSuffix(string(data), "\n"), "\n", "\n  ") + "\n")
}

func TestArgsByAgentPins(t *testing.T) {
	got := checkConfiguredPins(&Source{Targets: []string{"codex", "kiro"}}, "", "test", Server{Command: "npx", Args: []string{"safe@1.0.0"}, ArgsByAgent: map[string][]string{"kiro": {"unversioned"}, "codex": {"unversioned"}}})
	if len(got) != 2 || got[0].Target != "codex" || got[1].Target != "kiro" || got[0].Subject != "unversioned" || got[1].Subject != "unversioned" {
		t.Fatalf("findings: %+v", got)
	}
	got = checkConfiguredPins(&Source{Targets: []string{"codex", "kiro", "claude"}}, "", "test", Server{Command: "npx", Args: []string{"shared"}, ArgsByAgent: map[string][]string{"kiro": {"specific"}}})
	if len(got) != 2 || got[0].Target != "" || got[0].Subject != "shared" || got[1].Target != "kiro" || got[1].Subject != "specific" {
		t.Fatalf("shared and override findings: %+v", got)
	}
}

func TestArgsByAgentAccountInheritsAgent(t *testing.T) {
	s, workFile := accountService(t, "mcp:\n  targets: [claude, claude-work]\n  servers:\n    docs:\n      command: node\n      args: [shared]\n      argsByAgent: {claude: [account]}\n")
	plan, err := s.Preview()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Apply(plan.Revision); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(workFile)
	if err != nil || !strings.Contains(string(data), `"account"`) || strings.Contains(string(data), `"shared"`) {
		t.Fatalf("account file: %s %v", data, err)
	}
}

func TestArgsByAgentMergedYAMLRejectsNull(t *testing.T) {
	var doc yaml.Node
	if err := yaml.Unmarshal([]byte("base: &base {command: node, argsByAgent: {kiro: [null]}}\ntest: {<<: *base}\n"), &doc); err != nil {
		t.Fatal(err)
	}
	if _, err := ParseServers(&doc); err == nil {
		t.Fatal("accepted a merged null argument")
	}
}

func TestArgsByAgentSourceSave(t *testing.T) {
	s := testService(t)
	if err := os.WriteFile(s.ConfigPath, []byte("mcp:\n  servers:\n    test:\n      command: node\n      argsByAgent: {kiro: []}\n"), 0600); err != nil {
		t.Fatal(err)
	}
	source, err := LoadSource(s.ConfigPath)
	if err != nil {
		t.Fatal(err)
	}
	source.serversChanged = true
	if err := source.save(""); err != nil {
		t.Fatal(err)
	}
	source, err = LoadSource(s.ConfigPath)
	if err != nil {
		t.Fatal(err)
	}
	if args, ok := source.Servers["test"].ArgsByAgent["kiro"]; !ok || args == nil || len(args) != 0 {
		t.Fatalf("empty override lost: %#v", source.Servers["test"].ArgsByAgent)
	}
	data, err := json.Marshal(source.Servers["test"])
	if err != nil {
		t.Fatal(err)
	}
	var server Server
	if err := json.Unmarshal(data, &server); err != nil || server.ArgsByAgent["kiro"] == nil {
		t.Fatalf("JSON round trip: %s %v", data, err)
	}
}

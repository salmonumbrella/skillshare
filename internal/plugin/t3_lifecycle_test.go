package plugin

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestT3CodeSourceLifecycle(t *testing.T) {
	home, source := t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	s := &Service{ConfigPath: filepath.Join(home, "config.yaml"), StateDir: filepath.Join(home, "state"), T3CodeInfoPlist: filepath.Join(home, "Info.plist")}
	writePluginFile(t, source, "plugin.json", `{"name":"notes","version":"1.0.0","targets":["t3-code"]}`)
	writePluginFile(t, source, "README.md", "before")
	apply := func(r Request) Outcome {
		t.Helper()
		plan, err := s.Preview(context.Background(), r)
		if err != nil || plan.Blocked {
			t.Fatalf("preview %s: %v %#v", r.Action, err, plan)
		}
		result, err := s.Apply(context.Background(), r, plan.Revision)
		if err != nil || len(result.Results) != 1 {
			t.Fatalf("apply %s: %v %#v", r.Action, err, result)
		}
		return result.Results[0]
	}
	installed := apply(Request{Action: "add", Source: source, Targets: []string{t3CodeTarget}})
	dest := filepath.Join(s.t3CodeRoot(), "notes")
	if !strings.Contains(installed.Message, dest) || !strings.Contains(installed.Message, "Trust and Use") {
		t.Errorf("missing source location and activation guidance: %+v", installed)
	}
	writePluginFile(t, source, "README.md", "after")
	check, err := s.Preview(context.Background(), Request{Action: "check", Name: "notes"})
	if err != nil || len(check.Changes) != 1 || check.Changes[0].Action != "update-available" {
		t.Fatalf("check: %#v %v", check, err)
	}
	apply(Request{Action: "update", Name: "notes"})
	if b, err := os.ReadFile(filepath.Join(dest, "README.md")); err != nil || string(b) != "after" {
		t.Fatalf("updated content: %q %v", b, err)
	}
	// Enable and disable control Skillshare sync only. They must never
	// change T3's frontend selection or uninstall a selected folder.
	t.Setenv("T3CODE_HOME", home)
	data, _ := json.Marshal(map[string]any{"customFrontend": map[string]string{"directory": dest}})
	writePluginFile(t, home, "userdata/desktop-settings.json", string(data))
	apply(Request{Action: "disable", Name: "notes", Targets: []string{t3CodeTarget}})
	sync := Request{Action: "sync", Name: "notes"}
	blocked, err := s.Preview(context.Background(), sync)
	if err != nil || len(blocked.Changes) != 1 || !strings.Contains(blocked.Changes[0].Message, "Restore Bundled Frontend") {
		t.Fatalf("disable selected: %v %+v", err, blocked)
	}
	writePluginFile(t, home, "userdata/desktop-settings.json", "{}")
	apply(sync)
	if _, err := os.Stat(dest); !os.IsNotExist(err) {
		t.Fatalf("disabled copy remains: %v", err)
	}
	apply(Request{Action: "enable", Name: "notes", Targets: []string{t3CodeTarget}})
	apply(sync)
	if b, err := os.ReadFile(filepath.Join(dest, "README.md")); err != nil || string(b) != "after" {
		t.Fatalf("restored content: %q %v", b, err)
	}
	removed := apply(Request{Action: "remove", Name: "notes"})
	if !strings.Contains(removed.Message, "source") {
		t.Errorf("unexpected removal guidance: %+v", removed)
	}
	if _, err := os.Stat(dest); !os.IsNotExist(err) {
		t.Fatalf("managed source remains: %v", err)
	}
	if b, err := os.ReadFile(filepath.Join(source, "README.md")); err != nil || string(b) != "after" {
		t.Fatalf("original source changed: %q %v", b, err)
	}
}

func TestT3CodeSelectedFrontendAndMismatch(t *testing.T) {
	home, source := t.TempDir(), t.TempDir()
	t.Setenv("T3CODE_HOME", home)
	t.Setenv("HOME", home)
	s := &Service{ConfigPath: filepath.Join(home, "config.yaml"), StateDir: filepath.Join(home, "state"), T3CodeInfoPlist: filepath.Join(home, "Info.plist")}
	writePluginFile(t, home, "Info.plist", `<plist><dict><key>CFBundleIdentifier</key><string>com.t3tools.t3code</string><key>CFBundleShortVersionString</key><string>0.1.17</string></dict></plist>`)
	writePluginFile(t, source, "plugin.json", `{"name":"notes","targets":["t3-code"],"t3Versions":["v0.1.16"]}`)
	writePluginFile(t, home, "userdata/desktop-settings.json", `{"customFrontend":{"directory":"/fixture/dist"}}`)
	r := Request{Action: "add", Source: source, Targets: []string{t3CodeTarget}}
	plan, err := s.Preview(context.Background(), r)
	if err != nil || !plan.Blocked || len(plan.Changes) != 1 || plan.Changes[0].Compatibility != "incompatible" || plan.Changes[0].SelectedFrontend != "/fixture/dist" {
		t.Fatalf("expected mismatch and selection: %v %+v", err, plan)
	}
	writePluginFile(t, source, "plugin.json", `{"name":"notes","targets":["t3-code"],"t3Versions":["v0.1.17"]}`)
	writePluginFile(t, home, "userdata/desktop-settings.json", `{"customFrontend":{"server":"https://example.test/private"}}`)
	plan, err = s.Preview(context.Background(), r)
	if err != nil || plan.Blocked || len(plan.Changes) != 1 || plan.Changes[0].Compatibility != "compatible" || plan.Changes[0].SelectedFrontend != "server" {
		t.Fatalf("expected match with redacted server: %v %+v", err, plan)
	}
}

func TestT3CodeProtectsSelectedFolderAndRechecksDesktop(t *testing.T) {
	home, source := t.TempDir(), t.TempDir()
	t.Setenv("T3CODE_HOME", home)
	t.Setenv("HOME", home)
	s := &Service{ConfigPath: filepath.Join(home, "config.yaml"), StateDir: filepath.Join(home, "state"), T3CodeInfoPlist: filepath.Join(home, "Info.plist")}
	writePluginFile(t, source, "plugin.json", `{"name":"notes","targets":["t3-code"],"t3Versions":["v0.1.16"]}`)
	ctx := context.Background()
	r := Request{Action: "add", Source: source, Targets: []string{t3CodeTarget}}
	plan, err := s.Preview(ctx, r)
	if err != nil || plan.Blocked {
		t.Fatalf("add: %v %+v", err, plan)
	}
	if _, err = s.Apply(ctx, r, plan.Revision); err != nil {
		t.Fatal(err)
	}
	writePluginFile(t, home, "Info.plist", `<plist><dict><key>CFBundleIdentifier</key><string>com.t3tools.t3code</string><key>CFBundleShortVersionString</key><string>0.1.17</string></dict></plist>`)
	for _, action := range []string{"check", "sync"} {
		p, err := s.Preview(ctx, Request{Action: action, Name: "notes"})
		if err != nil || len(p.Changes) != 1 || p.Changes[0].Compatibility != "incompatible" || p.Changes[0].Action != "blocked" && !p.Changes[0].Failed {
			t.Errorf("%s: %v %+v", action, err, p)
		}
	}
	folder := filepath.Join(s.t3CodeRoot(), "notes", "dist")
	data, _ := json.Marshal(map[string]any{"customFrontend": map[string]string{"directory": folder}})
	writePluginFile(t, home, "userdata/desktop-settings.json", string(data))
	p, err := s.Preview(ctx, Request{Action: "remove", Name: "notes"})
	if err != nil || !p.Blocked || !strings.Contains(p.Changes[0].Message, "Restore Bundled Frontend") {
		t.Errorf("remove: %v %+v", err, p)
	}
}

func TestT3WebWorkspaceUnknownCompatibility(t *testing.T) {
	root := t.TempDir()
	writePluginFile(t, root, "apps/web/package.json", `{"name":"@t3tools/web","dependencies":{"@t3tools/contracts":"workspace:*"}}`)
	d, err := Discover(context.Background(), root)
	if err != nil || len(d.Candidates) != 1 || d.Candidates[0].TargetInfo[t3CodeTarget].Compatibility != "unknown" {
		t.Fatalf("workspace: %+v %v", d, err)
	}
}

func TestT3CodeSyncRestoresReviewedSourceOffline(t *testing.T) {
	home, source := t.TempDir(), t.TempDir()
	t.Setenv("T3CODE_HOME", home)
	t.Setenv("HOME", home)
	s := &Service{ConfigPath: filepath.Join(home, "config.yaml"), StateDir: filepath.Join(home, "state"), T3CodeInfoPlist: filepath.Join(home, "Info.plist")}
	writePluginFile(t, source, "plugin.json", `{"name":"notes","targets":["t3-code"],"t3Versions":["v0.1.17"]}`)
	writePluginFile(t, home, "Info.plist", `<plist><dict><key>CFBundleIdentifier</key><string>com.t3tools.t3code</string><key>CFBundleShortVersionString</key><string>0.1.17</string></dict></plist>`)
	ctx := context.Background()
	r := Request{Action: "add", Source: source, Targets: []string{t3CodeTarget}}
	p, err := s.Preview(ctx, r)
	if err != nil || p.Blocked {
		t.Fatalf("add: %v %+v", err, p)
	}
	if _, err = s.Apply(ctx, r, p.Revision); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(s.t3CodeRoot(), "notes")
	for _, dir := range []string{source, dest} {
		if err := os.RemoveAll(dir); err != nil {
			t.Fatal(err)
		}
	}
	r = Request{Action: "sync", Name: "notes"}
	p, err = s.Preview(ctx, r)
	if err != nil || len(p.Changes) != 1 || p.Changes[0].Action != "install" || p.Changes[0].Compatibility != "compatible" {
		t.Fatalf("sync: %v %+v", err, p)
	}
	if _, err = s.Apply(ctx, r, p.Revision); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dest, "plugin.json")); err != nil {
		t.Fatal(err)
	}
}

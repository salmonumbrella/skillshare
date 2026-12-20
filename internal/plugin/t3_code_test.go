package plugin

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestT3CodeDefinitionIsGlobalAndSourceOnly(t *testing.T) {
	var definition *TargetDefinition
	for _, candidate := range TargetDefinitions() {
		if candidate.Target == t3CodeTarget {
			candidate := candidate
			definition = &candidate
			break
		}
	}
	if definition == nil {
		t.Fatal("T3 Code target is missing")
	}
	if definition.Project {
		t.Fatal("T3 Code must be a global target")
	}
	if !slices.Equal(definition.Operations, []string{"add", "sync", "check", "update", "remove", "enable", "disable"}) {
		t.Fatalf("operations = %v", definition.Operations)
	}
}

func TestT3CodeDiscoveryRecognizesRoamSourceWithoutExecution(t *testing.T) {
	root := t.TempDir()
	writePluginFile(t, root, "updates/loader.js", `
// roam-chat-context
function getUpdateState() {}
function restoreBundledFrontend() {}
`)
	writePluginFile(t, root, "updates/source.py", `
ORIGIN = "https://github.com/pingdotgg/t3code.git"
STABLE = "v0.1.16"
FIRST = "v0.1.17-nightly.20261213.6145"
BASE = "v0.1.17-nightly.20261217.6360"
# A release mentioned in prose is not a pin: v0.1.18
PINS = {FIRST: "abc", BASE: "def"}
COMMITS = {"v0.1.16": "def"}
`)
	writePluginFile(t, root, "updates/macos.py", `
APP = Path("/Applications/T3 Code (Beta).app")
ASAR = "Contents/Resources/app.asar"
def desktop():
    return APP
`)
	writePluginFile(t, root, "README.md", "# Roam Chat Context\n\n**Stable [0.11.0]**\n")
	writePluginFile(t, root, "CHANGELOG.md", "## [0.11.0] - 2026-12-19\n")
	writePluginFile(t, root, "updates/build.sh", "touch should-not-run\n")

	discovery, err := Discover(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	if len(discovery.Candidates) != 1 {
		t.Fatalf("candidates = %+v", discovery.Candidates)
	}
	candidate := discovery.Candidates[0]
	if candidate.Name != "roam-chat-context" || !slices.Contains(candidate.Targets, t3CodeTarget) {
		t.Fatalf("candidate = %+v", candidate)
	}
	info := candidate.TargetInfo[t3CodeTarget]
	if info.Manifest != "updates/loader.js" || !slices.Contains(info.Components, "frontend") || info.Compatibility != "unknown" {
		t.Fatalf("T3 info = %+v", info)
	}
	if !slices.Equal(info.CompatibilityVersions, []string{"v0.1.16", "v0.1.17-nightly.20261213.6145", "v0.1.17-nightly.20261217.6360"}) || info.Version != "v0.11.0" {
		t.Fatalf("T3 metadata = %+v", info)
	}
	if _, err := os.Stat(filepath.Join(root, "should-not-run")); !os.IsNotExist(err) {
		t.Fatalf("discovery executed source code: %v", err)
	}
}

func TestT3CodeDiscoveryCanOptInFromNativeManifest(t *testing.T) {
	root := t.TempDir()
	writePluginFile(t, root, "plugin.json", `{"name":"demo","version":"1.0.0","targets":["t3-code"]}`)
	discovery, err := Discover(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	if len(discovery.Candidates) != 1 || !slices.Contains(discovery.Candidates[0].Targets, t3CodeTarget) {
		t.Fatalf("candidates = %+v", discovery.Candidates)
	}
	if got := discovery.Candidates[0].TargetInfo[t3CodeTarget].Manifest; got != "plugin.json" {
		t.Fatalf("manifest = %q", got)
	}
}

func TestT3CodePreviewUsesPlainIdentifier(t *testing.T) {
	home := t.TempDir()
	source := t.TempDir()
	writePluginFile(t, source, "plugin.json", `{"name":"demo-frontend","version":"v0.2.0","target":"t3-code"}`)
	s := &Service{ConfigPath: filepath.Join(home, "config.yaml"), StateDir: filepath.Join(home, "state")}
	plan, err := s.Preview(context.Background(), Request{Action: "add", Source: source, Targets: []string{t3CodeTarget}})
	if err != nil {
		t.Fatal(err)
	}
	if plan.Blocked || len(plan.Changes) != 1 {
		t.Fatalf("plan = %+v", plan)
	}
	change := plan.Changes[0]
	if change.Action != "install" || change.ID != "demo-frontend" || change.Binding.ID != "demo-frontend" {
		t.Fatalf("change = %+v", change)
	}
}

func TestT3CodeDesktopVersionRequiresVerifiedPlist(t *testing.T) {
	plist := filepath.Join(t.TempDir(), "Info.plist")
	writePluginFile(t, filepath.Dir(plist), filepath.Base(plist), `<?xml version="1.0"?>
<plist><dict>
<key>CFBundleIdentifier</key><string>com.t3tools.t3code</string>
<key>CFBundleShortVersionString</key><string>0.1.17</string>
</dict></plist>`)
	if got := t3CodeDesktopVersion(plist); got != "v0.1.17" {
		t.Fatalf("version = %q", got)
	}
	writePluginFile(t, filepath.Dir(plist), filepath.Base(plist), `<key>CFBundleIdentifier</key><string>com.other.app</string>
<key>CFBundleShortVersionString</key><string>0.1.17</string>`)
	if got := t3CodeDesktopVersion(plist); got != "" {
		t.Fatalf("unverified bundle version = %q", got)
	}
}

func TestT3CodeCompatibilityDistinguishesUnknownCompatibleAndIncompatible(t *testing.T) {
	info := TargetPackage{CompatibilityVersions: []string{"v0.1.17"}}
	if got := t3Compatibility(info, "v0.1.17"); got != "compatible" {
		t.Fatalf("compatible = %q", got)
	}
	if got := t3Compatibility(info, "v0.1.18"); got != "incompatible" {
		t.Fatalf("incompatible = %q", got)
	}
	if got := t3Compatibility(info, ""); got != "unknown" {
		t.Fatalf("unknown host = %q", got)
	}
	if got := t3Compatibility(TargetPackage{}, "v0.1.17"); got != "unknown" {
		t.Fatalf("unknown source = %q", got)
	}
}

func TestT3CodeApplyPreservesSourceOwnershipAndRefusesEdits(t *testing.T) {
	home := t.TempDir()
	s := &Service{ConfigPath: filepath.Join(home, "config.yaml"), StateDir: filepath.Join(home, "state")}
	source := t.TempDir()
	writePluginFile(t, source, "plugin.json", `{"name":"demo-frontend","targets":["t3-code"]}`)
	writePluginFile(t, source, "dist/index.html", "frontend")
	binding := Binding{ID: "demo-frontend", Source: "https://example.test/demo.git", Plugin: "demo-frontend", Digest: "source-digest", Version: "v0.2.0"}
	change := Change{Target: t3CodeTarget, Action: "install", Binding: binding}
	if err := s.applyT3Code(change, binding, source); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(s.t3CodeRoot(), binding.ID)
	marker := filepath.Join(s.t3CodeRoot(), ".skillshare-"+binding.ID+".json")
	if data, err := os.ReadFile(filepath.Join(dest, "dist/index.html")); err != nil || string(data) != "frontend" {
		t.Fatalf("staged source = %q, %v", data, err)
	}
	if _, err := os.Stat(marker); err != nil {
		t.Fatal(err)
	}
	items, _, err := s.localInventory(t3CodeTarget)
	if err != nil || len(items) != 1 || items[0].ID != binding.ID {
		t.Fatalf("inventory = %+v, %v", items, err)
	}

	if err := os.WriteFile(filepath.Join(dest, "dist/index.html"), []byte("user edit"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := s.applyT3Code(Change{Target: t3CodeTarget, Action: "remove", Binding: binding}, binding, ""); err == nil {
		t.Fatal("removed a locally edited frontend")
	}
	if _, err := os.Stat(filepath.Join(dest, "dist/index.html")); err != nil {
		t.Fatal("local edit was removed")
	}

	if err := os.WriteFile(filepath.Join(dest, "dist/index.html"), []byte("frontend"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := s.applyT3Code(Change{Target: t3CodeTarget, Action: "remove", Binding: binding}, binding, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dest); !os.IsNotExist(err) {
		t.Fatalf("staged source remains: %v", err)
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatalf("ownership marker remains: %v", err)
	}
}

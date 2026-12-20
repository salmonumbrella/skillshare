package plugin

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

const t3CodeTarget = "t3-code"

var t3VersionPattern = regexp.MustCompile(`\bv[0-9]+\.[0-9]+\.[0-9]+(?:-nightly\.[0-9]{8}\.[0-9]+)?\b`)
var roamVersionPattern = regexp.MustCompile(`(?m)^## \[([0-9]+\.[0-9]+\.[0-9]+)\]`)
var roamPins = regexp.MustCompile(`(?m)^(?:STABLES?|FIRST|BASE)\s*=\s*(\([^\n]+\)|"v[0-9.]+(?:-nightly[.][0-9]{8}[.][0-9]+)?")`)
var t3ExactVersion = regexp.MustCompile(`^v[0-9]+\.[0-9]+\.[0-9]+(-nightly\.[0-9]{8}\.[0-9]+)?$`)
var t3InfoValue = regexp.MustCompile(`<key>([^<]+)</key>\s*<string>([^<]+)</string>`)

func readT3File(root, rel string) ([]byte, bool) {
	path := filepath.Join(root, filepath.FromSlash(rel))
	if noSymlink(root, path) != nil {
		return nil, false
	}
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > 4<<20 {
		return nil, false
	}
	data, err := os.ReadFile(path)
	return data, err == nil
}

// t3CodeInfo recognizes Roam Chat Context from its checked-in, reviewable
// integration files. It never imports or executes Python/JavaScript.
func t3CodeInfo(root string) (TargetPackage, bool) {
	loaderPath := "updates/loader.js"
	loader, loaderOK := readT3File(root, loaderPath)
	source, sourceOK := readT3File(root, "updates/source.py")
	macos, macosOK := readT3File(root, "updates/macos.py")
	if !loaderOK || !sourceOK || !macosOK {
		return TargetPackage{}, false
	}
	if !strings.Contains(string(loader), "getUpdateState") ||
		!strings.Contains(string(loader), "restoreBundledFrontend") ||
		!strings.Contains(string(source), `ORIGIN = "https://github.com/pingdotgg/t3code.git"`) ||
		!strings.Contains(string(source), "PINS") || !strings.Contains(string(source), "COMMITS") ||
		!strings.Contains(string(macos), "T3 Code (Beta).app") ||
		!strings.Contains(string(macos), "ASAR") || !strings.Contains(string(macos), "def desktop") {
		return TargetPackage{}, false
	}
	// The loader and pin files are not sufficient on their own to identify the
	// integration. Keep the source marker specific to Roam without reading any
	// credentials or user state.
	readme, _ := readT3File(root, "README.md")
	if !strings.Contains(strings.ToLower(string(readme)), "roam chat context") &&
		!strings.Contains(strings.ToLower(string(loader)), "roam-chat-context") {
		return TargetPackage{}, false
	}

	versions := t3Versions(strings.Join(roamPins.FindAllString(string(source), -1), "\n"))
	info := TargetPackage{
		Manifest:              loaderPath,
		Components:            []string{"frontend"},
		Compatibility:         "unknown",
		CompatibilityVersions: versions,
	}
	changelog, _ := readT3File(root, "CHANGELOG.md")
	if match := roamVersionPattern.FindStringSubmatch(string(changelog)); len(match) == 2 {
		info.Version = "v" + match[1]
	}
	return info, true
}

func t3Versions(source string) []string {
	seen := map[string]bool{}
	for _, version := range t3VersionPattern.FindAllString(source, -1) {
		seen[version] = true
	}
	versions := make([]string, 0, len(seen))
	for version := range seen {
		versions = append(versions, version)
	}
	slices.Sort(versions)
	return versions
}

func (s *Service) t3CodeRoot() string { return filepath.Join(s.managedRoot(), t3CodeTarget) }

func (s *Service) t3CodeHost(target string) Host {
	h := Host{
		Target:    target,
		Status:    HostReady,
		Installed: []Installed{},
		NoteKey:   "plugins.note.t3Code",
		Note:      "Skillshare stages reviewed frontend source only. Select and trust a built folder in T3 separately.",
	}
	h.Version = t3CodeDesktopVersion(s.T3CodeInfoPlist)
	h.SelectedFrontend = t3SelectedFrontend()
	items, fingerprint, err := s.localInventory(t3CodeTarget)
	if err != nil {
		h.fail(err)
		return h
	}
	h.Installed, h.Fingerprint = items, fingerprint
	return h
}

// t3CodeDesktopVersion reads only the stable, documented Info.plist schema of
// the official macOS app. It deliberately does not invoke the app or a `t3`
// shim, both of which could start a native process while merely checking a
// plugin plan. Linux/nightly installations remain unknown until a verified
// native schema is available.
func t3CodeDesktopVersion(override string) string {
	path := override
	if path == "" {
		path = "/Applications/T3 Code (Beta).app/Contents/Info.plist"
	}
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > 4<<20 {
		return ""
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	values := map[string]string{}
	for _, match := range t3InfoValue.FindAllStringSubmatch(string(data), -1) {
		if len(match) == 3 {
			values[match[1]] = match[2]
		}
	}
	if values["CFBundleIdentifier"] != "com.t3tools.t3code" || !regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+$`).MatchString(values["CFBundleShortVersionString"]) {
		return ""
	}
	return "v" + values["CFBundleShortVersionString"]
}

// Use the same ownership, edit detection and replacement rules as local
// plugin packages. T3 Code's selected build lives outside this source copy.
func (s *Service) applyT3Code(c Change, b Binding, source string) error {
	if !validTargetID(t3CodeTarget, b.ID) {
		return fmt.Errorf("invalid T3 Code frontend identifier")
	}
	if s.t3SelectedSource(b, t3SelectedFrontend()) {
		return fmt.Errorf("choose View → Restore Bundled Frontend in T3 Code before changing the selected source folder")
	}
	remove := c.Action == "remove" || c.Action == "uninstall"
	snapshot := s.snapshotPath(b, c.Target)
	cleanup := false
	if remove && b.Source != "" {
		if _, err := os.Lstat(snapshot); err == nil {
			if !s.ownedSnapshot(b, c.Target) {
				return fmt.Errorf("T3 source snapshot changed or belongs to another installation")
			}
			cleanup = true
		} else if !os.IsNotExist(err) {
			return err
		}
	}
	root := s.t3CodeRoot()
	if err := s.applyLocalIn(localFolderLayout{root, s.managedRoot(), root, nil}, c, b, source); err != nil {
		return err
	}
	if cleanup {
		return os.RemoveAll(snapshot)
	}
	return nil
}

// Read the desktop selection only. Do not expose a server URL, read the
// selected directory, or interpret a saved choice as a running session.
func t3SelectedFrontend() string {
	root := strings.TrimSpace(os.Getenv("T3CODE_HOME"))
	if root == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "unknown"
		}
		root = filepath.Join(home, ".t3")
	}
	if !filepath.IsAbs(root) {
		return "unknown"
	}
	data, ok := readT3File(root, "userdata/desktop-settings.json")
	if !ok {
		return "unknown"
	}
	var settings struct {
		CustomFrontend *struct{ Directory, Server string }
	}
	if json.Unmarshal(data, &settings) != nil {
		return "unknown"
	}
	selected := settings.CustomFrontend
	if selected == nil {
		return "bundled"
	}
	if selected.Server != "" {
		return "server"
	}
	if filepath.IsAbs(selected.Directory) && !strings.ContainsAny(selected.Directory, "\r\n\x1b") {
		return selected.Directory
	}
	return "unknown"
}

func t3Compatibility(info TargetPackage, hostVersion string) string {
	if len(info.CompatibilityVersions) == 0 || strings.TrimSpace(hostVersion) == "" {
		return "unknown"
	}
	actual := strings.TrimSpace(hostVersion)
	if !t3ExactVersion.MatchString(actual) {
		return "unknown"
	}
	if slices.Contains(info.CompatibilityVersions, actual) {
		return "compatible"
	}
	return "incompatible"
}

func setT3Compatibility(c *Change, info TargetPackage, host Host) bool {
	status := t3Compatibility(info, host.Version)
	c.Compatibility = status
	c.SelectedFrontend = host.SelectedFrontend
	if status != "incompatible" {
		return true
	}
	c.Action = "blocked"
	c.Message = fmt.Sprintf("T3 Code %s is incompatible with the reviewed frontend (supports %s)", host.Version, strings.Join(info.CompatibilityVersions, ", "))
	c.MessageKey = "plugins.problem.t3Compatibility"
	c.MessageArgs = map[string]string{"installed": host.Version, "supported": strings.Join(info.CompatibilityVersions, ", ")}
	return false
}

func (s *Service) t3SelectedSource(b Binding, selected string) bool {
	if !filepath.IsAbs(selected) {
		return false
	}
	if resolved, err := filepath.EvalSymlinks(selected); err == nil {
		selected = resolved
	}
	for _, root := range []string{filepath.Join(s.t3CodeRoot(), b.ID), s.snapshotPath(b, t3CodeTarget)} {
		if resolved, err := filepath.EvalSymlinks(root); err == nil {
			root = resolved
		}
		if rel, err := filepath.Rel(root, selected); err == nil && filepath.IsLocal(rel) {
			return true
		}
	}
	return false
}

func (s *Service) t3SyncInfo(ctx context.Context, c Change) (TargetPackage, error) {
	if c.Action == "noop" {
		candidate, err := inspect(filepath.Join(s.t3CodeRoot(), c.Binding.ID))
		if err != nil {
			return TargetPackage{}, err
		}
		return candidate.TargetInfo[t3CodeTarget], nil
	}
	// Match materialize: an unchanged, reviewed snapshot can be restored
	// offline, even if the original source has moved on to a different pin.
	b := c.Binding
	var d *Discovery
	var err error
	if s.ownedSnapshot(b, c.Target) {
		d, err = discoverRoot(filepath.Join(s.snapshotPath(b, c.Target), "content"), b.Source, b.Entry)
	} else {
		ref := b.Commit
		if ref == "" {
			ref = b.SourceRef
		}
		d, err = s.discover(ctx, b.Source, ref, b.Entry)
	}
	if err != nil {
		return TargetPackage{}, err
	}
	candidate, err := updateCandidate(d, c.Binding.Plugin, t3CodeTarget)
	if err != nil {
		return TargetPackage{}, err
	}
	return candidate.TargetInfo[t3CodeTarget], nil
}

// T3's documented custom frontend workflow builds the web workspace of a
// fork. Neither the workspace name nor its version establishes compatibility.
func t3WebWorkspace(root string) bool {
	data, ok := readT3File(root, "apps/web/package.json")
	if !ok {
		return false
	}
	var pkg struct {
		Name         string
		Dependencies map[string]string
	}
	return json.Unmarshal(data, &pkg) == nil && pkg.Name == "@t3tools/web" && pkg.Dependencies["@t3tools/contracts"] != ""
}

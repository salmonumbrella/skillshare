// Package profile owns profile definitions and selection rules.
package profile

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"skillshare/internal/pattern"
)

var validName = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,63}$`)

type SkillSelection struct {
	Include        []string `json:"include"`
	Exclude        []string `json:"exclude"`
	IncludePresent bool     `json:"-"`
	ExcludePresent bool     `json:"-"`
}

type Definition struct {
	Name, Description string
	Extends           []string
	bases             map[string][]Definition
	other             map[string]*SkillSelection
	Skills            *SkillSelection
	Usable            bool
	Reason            string
	unknown           bool
}

type Catalog struct {
	Present     bool
	Definitions map[string]Definition
	Reason      string
}

type SelectionPreview struct {
	Origins                            map[string]string
	Selected, Unmatched, InertExcludes []string
}

// Preview lists the selected names and include patterns that match no name.
func Preview(d Definition, names []string) (SelectionPreview, error) {
	return d.Preview("skills", names)
}
func (d Definition) Preview(kind string, names []string) (SelectionPreview, error) {
	result := SelectionPreview{Origins: map[string]string{}}
	if !d.Usable {
		return result, fmt.Errorf("profile %q is unusable: %s", d.Name, d.Reason)
	}
	for _, name := range names {
		if selected, origin := d.decision(kind, name); selected {
			if origin != "" && origin != d.Name {
				result.Origins[name] = origin
			}
			result.Selected = append(result.Selected, name)
		}
	}
	addUnmatched := func(p string) {
		if !slices.Contains(result.Unmatched, p) {
			result.Unmatched = append(result.Unmatched, p)
		}
	}
	for _, base := range d.bases[kind] {
		preview, err := base.Preview(kind, names)
		if err != nil {
			return result, err
		}
		for _, p := range preview.Unmatched {
			addUnmatched(p)
		}
	}
	if d.selection(kind) == nil {
		return result, nil
	}
	include, exclude, err := pattern.Normalize(d.selection(kind).Include, d.selection(kind).Exclude)
	if err != nil {
		return result, err
	}
	if len(include) == 0 && len(d.Extends) == 0 {
		result.InertExcludes = exclude
	}
	for _, p := range include {
		found := false
		for _, name := range names {
			if _, matched := pattern.FirstMatch(name, []string{p}); matched {
				found = true
				break
			}
		}
		if !found {
			addUnmatched(p)
		}
	}
	return result, nil
}

func ValidateName(name string) error {
	if name == "none" || !validName.MatchString(name) {
		return fmt.Errorf("invalid profile name %q: use lowercase letters, digits, underscores or hyphens (1–64 characters); none is reserved", name)
	}
	return nil
}

func ValidateDefinition(d Definition) error {
	if err := ValidateName(d.Name); err != nil {
		return err
	}
	if strings.ContainsAny(d.Description, "\r\n") {
		return fmt.Errorf("profile %q: description must be one line", d.Name)
	}
	for _, kind := range kinds {
		sel := d.selection(kind)
		if sel == nil {
			continue
		}
		if len(d.Extends) == 0 && sel.ExcludePresent && !sel.IncludePresent {
			return fmt.Errorf("profile %q: %s exclude requires an include; add include: [\"*\"]", d.Name, kind)
		}
		if _, _, err := pattern.Normalize(sel.Include, sel.Exclude); err != nil {
			return err
		}
	}
	return nil
}

func (d Definition) Selects(name string) bool {
	selected, _ := d.decision("skills", name)
	return selected
}

// The first base that selects a name decides its origin.
func (d Definition) decision(kind, name string) (bool, string) {
	if !d.Usable {
		return false, ""
	}
	if d.selection(kind) != nil {
		include, exclude, err := pattern.Normalize(d.selection(kind).Include, d.selection(kind).Exclude)
		if _, blocked := pattern.FirstMatch(name, exclude); err != nil || blocked {
			return false, ""
		}
		if _, own := pattern.FirstMatch(name, include); own {
			return true, d.Name
		}
		if len(d.bases[kind]) == 0 {
			return len(d.Extends) > 0 && !d.selection(kind).IncludePresent, d.Name
		}
	}
	if len(d.bases[kind]) == 0 {
		return true, ""
	}
	for _, base := range d.bases[kind] {
		if selected, origin := base.decision(kind, name); selected {
			return true, origin
		}
	}
	return false, ""
}

var kinds = []string{"skills", "mcp", "hooks", "plugins"}

func (d Definition) selection(kind string) *SkillSelection {
	if kind == "skills" {
		return d.Skills
	}
	return d.other[kind]
}
func (d Definition) Restricts(kind string) bool {
	return d.selection(kind) != nil || len(d.bases[kind]) > 0
}

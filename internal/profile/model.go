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
	bases             []Definition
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
	result := SelectionPreview{Origins: map[string]string{}}
	if !d.Usable {
		return result, fmt.Errorf("profile %q is unusable: %s", d.Name, d.Reason)
	}
	for _, name := range names {
		if selected, origin := d.decision(name, map[string]selection{}); selected {
			if origin != "" && origin != d.Name {
				result.Origins[name] = origin
			}
			result.Selected = append(result.Selected, name)
		}
	}
	err := d.collectUnmatched(d.Name, names, map[string]bool{}, &result)
	return result, err
}

func (d Definition) collectUnmatched(root string, names []string, visited map[string]bool, result *SelectionPreview) error {
	if visited[d.Name] {
		return nil
	}
	visited[d.Name] = true
	for _, base := range d.bases {
		if err := base.collectUnmatched(root, names, visited, result); err != nil {
			return err
		}
	}
	if d.Skills == nil {
		return nil
	}
	include, exclude, err := pattern.Normalize(d.Skills.Include, d.Skills.Exclude)
	if err != nil {
		return err
	}
	if d.Name == root && len(include) == 0 && len(d.Extends) == 0 {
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
		if !found && !slices.Contains(result.Unmatched, p) {
			result.Unmatched = append(result.Unmatched, p)
		}
	}
	return nil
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
	if d.Skills == nil {
		return nil
	}
	if len(d.Extends) == 0 && d.Skills.ExcludePresent && !d.Skills.IncludePresent {
		return fmt.Errorf("profile %q: exclude requires an include; add include: [\"*\"]", d.Name)
	}
	_, _, err := pattern.Normalize(d.Skills.Include, d.Skills.Exclude)
	return err
}

func (d Definition) Selects(name string) bool {
	selected, _ := d.decision(name, map[string]selection{})
	return selected
}

type selection struct {
	selected bool
	origin   string
}

// The first base that selects a name decides its origin.
func (d Definition) decision(name string, memo map[string]selection) (bool, string) {
	if prior, ok := memo[d.Name]; ok {
		return prior.selected, prior.origin
	}
	selected, origin := d.evaluate(name, memo)
	memo[d.Name] = selection{selected, origin}
	return selected, origin
}

func (d Definition) evaluate(name string, memo map[string]selection) (bool, string) {
	if !d.Usable {
		return false, ""
	}
	if d.Skills != nil {
		include, exclude, err := pattern.Normalize(d.Skills.Include, d.Skills.Exclude)
		if _, blocked := pattern.FirstMatch(name, exclude); err != nil || blocked {
			return false, ""
		}
		if _, own := pattern.FirstMatch(name, include); own {
			return true, d.Name
		}
		if len(d.bases) == 0 {
			return len(d.Extends) > 0 && !d.Skills.IncludePresent, d.Name
		}
	}
	if len(d.bases) == 0 {
		return true, ""
	}
	for _, base := range d.bases {
		if selected, origin := base.decision(name, memo); selected {
			return true, origin
		}
	}
	return false, ""
}

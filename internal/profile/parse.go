package profile

import (
	"errors"
	"fmt"
	"maps"
	"slices"

	"gopkg.in/yaml.v3"
)

var errUnknownKey = errors.New("unknown")

// Parse reports unusable definitions without making configuration load fail.
func Parse(node *yaml.Node) Catalog {
	c := Catalog{Definitions: make(map[string]Definition)}
	if node == nil || node.Kind == 0 {
		return c
	}
	c.Present = true
	if node.Kind != yaml.MappingNode {
		c.Reason = "profiles must be a mapping"
		return c
	}
	for i := 0; i+1 < len(node.Content); i += 2 {
		key, value := node.Content[i], node.Content[i+1]
		d := Definition{Name: key.Value, Usable: true, bases: map[string][]Definition{}, other: map[string]*SkillSelection{}}
		if key.Kind != yaml.ScalarNode || key.Tag != "!!str" {
			d.Usable, d.Reason = false, "profile name must be a string"
		} else if _, exists := c.Definitions[d.Name]; exists {
			d.Usable, d.Reason = false, "duplicate profile name"
		} else if err := parseDefinition(&d, value); err != nil {
			d.Usable, d.Reason = false, err.Error()
			d.unknown = errors.Is(err, errUnknownKey)
		}
		c.Definitions[d.Name] = d
	}
	c.resolveBases()
	return c
}

// Resolve once per definition, sharing the resolved subtrees of diamonds.
func (c Catalog) resolveBases() {
	visiting, done := map[string]bool{}, map[string]bool{}
	var visit func(string) Definition
	visit = func(name string) Definition {
		d := c.Definitions[name]
		if done[name] || (!d.Usable && !d.unknown) {
			return d
		}
		visiting[name] = true
		for _, parent := range d.Extends {
			if _, ok := c.Definitions[parent]; !ok {
				d.Usable, d.unknown, d.Reason = false, false, fmt.Sprintf("base profile %q does not exist", parent)
				break
			}
			if visiting[parent] {
				d.Usable, d.unknown, d.Reason = false, false, fmt.Sprintf("inheritance cycle through profile %q", parent)
				break
			}
			base := visit(parent)
			if !base.Usable {
				d.Usable, d.unknown, d.Reason = false, base.unknown, fmt.Sprintf("base profile %q is unusable: %s", parent, base.Reason)
				break
			}
			for _, kind := range kinds {
				if base.Restricts(kind) {
					d.bases[kind] = append(d.bases[kind], base)
				}
			}
		}
		visiting[name], done[name] = false, true
		c.Definitions[name] = d
		return d
	}
	// Stable traversal keeps cycle diagnostics consistent across reads.
	for _, name := range slices.Sorted(maps.Keys(c.Definitions)) {
		visit(name)
	}
}

// ValidateSection rejects invalid definitions when a user submits new config.
func ValidateSection(node *yaml.Node) error {
	c := Parse(node)
	if c.Reason != "" {
		return fmt.Errorf("%s", c.Reason)
	}
	for _, name := range slices.Sorted(maps.Keys(c.Definitions)) {
		if d := c.Definitions[name]; !d.Usable && !d.unknown {
			return fmt.Errorf("profile %q: %s", name, d.Reason)
		}
	}
	return nil
}

func parseDefinition(d *Definition, node *yaml.Node) error {
	if node.Kind != yaml.MappingNode {
		return fmt.Errorf("profile %q must be a mapping", d.Name)
	}
	seen := make(map[string]bool)
	var unknown error
	for i := 0; i+1 < len(node.Content); i += 2 {
		key, value := node.Content[i].Value, node.Content[i+1]
		if seen[key] {
			return fmt.Errorf("duplicate profile key %q", key)
		}
		seen[key] = true
		switch key {
		case "extends":
			names, err := stringList("extends", value)
			if err != nil {
				return err
			}
			d.Extends = names
		case "description":
			if value.Kind != yaml.ScalarNode || value.Tag != "!!str" {
				return fmt.Errorf("description must be a string")
			}
			d.Description = value.Value
		case "skills", "mcp", "hooks", "plugins":
			sel := &SkillSelection{}
			if key == "skills" {
				d.Skills = sel
			} else {
				d.other[key] = sel
			}
			if err := parseSelection(key, sel, value); err != nil {
				if !errors.Is(err, errUnknownKey) {
					return err
				}
				unknown = err
			}
		default:
			if unknown == nil {
				unknown = fmt.Errorf("%w profile key %q", errUnknownKey, key)
			}
		}
	}
	if err := ValidateDefinition(*d); err != nil {
		return err
	}
	return unknown
}

func parseSelection(kind string, skills *SkillSelection, node *yaml.Node) error {
	if node.Tag == "!!null" {
		return nil
	}
	if node.Kind != yaml.MappingNode {
		return fmt.Errorf("%s must be a mapping", kind)
	}
	seen := make(map[string]bool)
	var unknown error
	for i := 0; i+1 < len(node.Content); i += 2 {
		key, value := node.Content[i].Value, node.Content[i+1]
		if seen[key] {
			return fmt.Errorf("duplicate %s key %q", kind, key)
		}
		seen[key] = true
		if key != "include" && key != "exclude" {
			if unknown == nil {
				unknown = fmt.Errorf("%w %s key %q", errUnknownKey, kind, key)
			}
			continue
		}
		values, err := stringList(kind+"."+key, value)
		if err != nil {
			return err
		}
		if key == "include" {
			skills.Include, skills.IncludePresent = values, true
		} else {
			skills.Exclude, skills.ExcludePresent = values, true
		}
	}
	return unknown
}

func stringList(field string, value *yaml.Node) ([]string, error) {
	if value.Kind != yaml.SequenceNode {
		return nil, fmt.Errorf("%s must be a list of strings", field)
	}
	values := make([]string, 0, len(value.Content))
	for _, item := range value.Content {
		if item.Kind != yaml.ScalarNode || item.Tag != "!!str" {
			return nil, fmt.Errorf("%s must be a list of strings", field)
		}
		values = append(values, item.Value)
	}
	return values, nil
}

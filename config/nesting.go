package config

import (
	"fmt"
	"slices"
	"strings"
)

const (
	// flagKeySeparator separates a nested flag's name from its parent's key.
	flagKeySeparator = ":"
	// maxNestingDepth is the number of levels allowed below a top-level flag.
	maxNestingDepth  = 8
	maxMatrixEntries = 100
)

// validateNesting checks parents, nested keys, depth, and each ParentMatrix
// against the normalized documents, whose values have JSON types.
func validateNesting(flags map[string]map[string]any) error {
	for key, flag := range flags {
		parentKey, _ := flag["parent"].(string)
		matrix, _ := flag["parentMatrix"].(map[string]any)
		if parentKey == "" {
			if matrix != nil {
				return fmt.Errorf("shipd: flag %q parentMatrix requires a parent flag", key)
			}
			continue
		}
		name, nested := strings.CutPrefix(key, parentKey+flagKeySeparator)
		if !nested || strings.TrimSpace(name) == "" || name == "__proto__" || strings.Contains(name, flagKeySeparator) {
			return fmt.Errorf("shipd: nested flag key must be %q, got %q", parentKey+flagKeySeparator+"<name>", key)
		}
		parent, ok := flags[parentKey]
		if !ok {
			return fmt.Errorf("shipd: flag %q parent flag %q is not declared in this config", key, parentKey)
		}
		// Each nested key is longer than its parent's, so the chain cannot cycle.
		depth := 1
		for ancestor := parent; depth <= maxNestingDepth; depth++ {
			next, ok := flags[str(ancestor["parent"])]
			if !ok {
				break
			}
			ancestor = next
		}
		if depth > maxNestingDepth {
			return fmt.Errorf("shipd: flag %q: flags nest at most %d levels deep", key, maxNestingDepth)
		}
		if err := validateMatrix(flag, parent, matrix); err != nil {
			return fmt.Errorf("shipd: flag %q parentMatrix: %w", key, err)
		}
	}
	return nil
}

func validateMatrix(flag, parent, matrix map[string]any) error {
	if len(matrix) == 0 {
		return nil
	}
	if len(matrix) > maxMatrixEntries {
		return fmt.Errorf("at most %d entries are supported", maxMatrixEntries)
	}
	var keys []string
	switch parent["type"] {
	case "boolean":
		keys = []string{"false", "true"}
	case "variant":
		keys = stringList(parent["variants"])
	default:
		return fmt.Errorf("a %s parent does not support parentMatrix", parent["type"])
	}
	for parentValue, value := range matrix {
		if !slices.Contains(keys, parentValue) {
			return fmt.Errorf("%q is not a parent value (%s)", parentValue, strings.Join(keys, ", "))
		}
		kind := str(flag["type"])
		valid := validValue(kind, value)
		if kind == "variant" {
			valid = valid && slices.Contains(stringList(flag["variants"]), value.(string))
		}
		if !valid {
			return fmt.Errorf("value for %q must match the %s flag", parentValue, kind)
		}
	}
	return nil
}

func str(v any) string { s, _ := v.(string); return s }

// stringList reads a decoded JSON array of strings.
func stringList(v any) []string {
	items, _ := v.([]any)
	list := make([]string, 0, len(items))
	for _, item := range items {
		if s, ok := item.(string); ok {
			list = append(list, s)
		}
	}
	return list
}

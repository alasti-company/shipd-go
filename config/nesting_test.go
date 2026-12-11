package config

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"
)

func TestNestedFlags(t *testing.T) {
	c := ShipdConfig{
		"new-checkout": {Type: "boolean", Default: false, Description: "Redesigned checkout flow", Tags: []string{"checkout"}},
		"new-checkout:payment-methods": {
			Parent:       "new-checkout",
			Type:         "variant",
			Variants:     []string{"new", "old"},
			Default:      "new",
			ParentMatrix: map[string]any{"false": "old", "true": "new"},
		},
		"new-checkout:payment-methods:apple-pay": {Parent: "new-checkout:payment-methods", Type: "boolean", Default: false},
		"search":                                 {Type: "variant", Variants: []string{"control", "semantic"}, Default: "control"},
		"search:limit":                           {Parent: "search", Type: "number", Default: 10, ParentMatrix: map[string]any{"semantic": 50}},
		"page-size":                              {Type: "number", Default: 25},
		"page-size:empty":                        {Parent: "page-size", Type: "boolean", Default: false, ParentMatrix: map[string]any{}},
	}
	data, err := json.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	var document struct {
		Flags map[string]map[string]any `json:"flags"`
	}
	if err := json.Unmarshal(data, &document); err != nil {
		t.Fatal(err)
	}
	// The flat shape defineFlags emits and the CLI loads.
	want := map[string]any{
		"parent":       "new-checkout",
		"parentMatrix": map[string]any{"false": "old", "true": "new"},
		"type":         "variant",
		"variants":     []any{"new", "old"},
		"default":      "new",
		"tags":         []any{},
		"lifecycle":    "active",
	}
	if got := document.Flags["new-checkout:payment-methods"]; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	if got := document.Flags["search:limit"]["parentMatrix"]; !reflect.DeepEqual(got, map[string]any{"semantic": float64(50)}) {
		t.Fatal(got)
	}
	for _, key := range []string{"new-checkout", "page-size"} {
		if _, ok := document.Flags[key]["parent"]; ok {
			t.Fatalf("%s has a parent: %v", key, document.Flags[key])
		}
	}
	if _, ok := document.Flags["page-size:empty"]["parentMatrix"]; ok {
		t.Fatal("empty matrix was encoded")
	}
	defaults, err := c.Defaults()
	if err != nil || defaults["new-checkout:payment-methods:apple-pay"] != false {
		t.Fatal(defaults, err)
	}
}

func TestNestedFlagValidation(t *testing.T) {
	parent := FlagDefinition{Type: "boolean", Default: false}
	child := func(d FlagDefinition) FlagDefinition {
		d.Parent = "parent"
		if d.Type == "" {
			d.Type, d.Default = "boolean", false
		}
		return d
	}
	for _, tc := range []struct {
		name    string
		config  ShipdConfig
		message string
	}{
		{"missing parent", ShipdConfig{"parent:a": child(FlagDefinition{})}, `parent flag "parent" is not declared`},
		{"key without the parent prefix", ShipdConfig{"parent": parent, "other": child(FlagDefinition{})}, `nested flag key must be "parent:<name>"`},
		{"empty name", ShipdConfig{"parent": parent, "parent:": child(FlagDefinition{})}, `nested flag key must be`},
		{"blank name", ShipdConfig{"parent": parent, "parent: ": child(FlagDefinition{})}, `nested flag key must be`},
		{"reserved name", ShipdConfig{"parent": parent, "parent:__proto__": child(FlagDefinition{})}, `nested flag key must be`},
		{"name with the separator", ShipdConfig{"parent": parent, "parent:a:b": child(FlagDefinition{})}, `nested flag key must be`},
		{"matrix without a parent", ShipdConfig{"a": {Type: "boolean", Default: false, ParentMatrix: map[string]any{"true": true}}}, "parentMatrix requires a parent flag"},
		{"matrix key the parent cannot serve", ShipdConfig{"parent": parent, "parent:a": child(FlagDefinition{ParentMatrix: map[string]any{"maybe": true}})}, `"maybe" is not a parent value (false, true)`},
		{"matrix value the child cannot serve", ShipdConfig{"parent": parent, "parent:a": child(FlagDefinition{ParentMatrix: map[string]any{"true": "yes"}})}, `value for "true" must match the boolean flag`},
		{"matrix value outside the child's variants", ShipdConfig{"parent": parent, "parent:a": child(FlagDefinition{Type: "variant", Variants: []string{"x"}, Default: "x", ParentMatrix: map[string]any{"true": "y"}})}, `value for "true" must match the variant flag`},
		{"matrix key outside the parent's variants", ShipdConfig{"parent": {Type: "variant", Variants: []string{"control"}, Default: "control"}, "parent:a": child(FlagDefinition{ParentMatrix: map[string]any{"semantic": true}})}, `"semantic" is not a parent value (control)`},
		{"matrix on a number parent", ShipdConfig{"parent": {Type: "number", Default: 1}, "parent:a": child(FlagDefinition{ParentMatrix: map[string]any{"1": true}})}, "a number parent does not support parentMatrix"},
		{"matrix on a JSON parent", ShipdConfig{"parent": {Type: "json", Default: nil}, "parent:a": child(FlagDefinition{ParentMatrix: map[string]any{"x": true}})}, "a json parent does not support parentMatrix"},
		{"invalid child definition", ShipdConfig{"parent": parent, "parent:a": child(FlagDefinition{Type: "boolean", Default: "no"})}, "invalid boolean default"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.config.Validate()
			if err == nil || !strings.Contains(err.Error(), tc.message) {
				t.Fatalf("Validate() = %v, want %q", err, tc.message)
			}
			if _, err := json.Marshal(tc.config); err == nil {
				t.Fatal("invalid config marshaled")
			}
		})
	}
	matrix := map[string]any{}
	for i := 0; i <= maxMatrixEntries; i++ {
		matrix[fmt.Sprint(i)] = true
	}
	variants := make([]string, 0, len(matrix))
	for key := range matrix {
		variants = append(variants, key)
	}
	tooMany := ShipdConfig{"parent": {Type: "variant", Variants: variants, Default: "0"}, "parent:a": child(FlagDefinition{ParentMatrix: matrix})}
	if err := tooMany.Validate(); err == nil || !strings.Contains(err.Error(), "at most 100 entries") {
		t.Fatal(err)
	}
}

func TestNestingDepth(t *testing.T) {
	chain := func(levels int) ShipdConfig {
		c := ShipdConfig{"root": {Type: "boolean", Default: false}}
		key := "root"
		for i := 1; i <= levels; i++ {
			child := fmt.Sprintf("%s:l%d", key, i)
			c[child] = FlagDefinition{Parent: key, Type: "boolean", Default: false}
			key = child
		}
		return c
	}
	if err := chain(maxNestingDepth).Validate(); err != nil {
		t.Fatal(err)
	}
	if err := chain(maxNestingDepth + 1).Validate(); err == nil || !strings.Contains(err.Error(), "flags nest at most 8 levels deep") {
		t.Fatal(err)
	}
}

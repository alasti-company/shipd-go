// Package traits normalizes scalar Shipd targeting attributes.
package traits

import (
	"encoding/json"
	"math"
	"reflect"
)

const MaxExactNumber = 1<<53 - 1

// ExactJSONNumber reads a number within the range where adjacent JSON integers
// remain distinct across the Go and JavaScript SDKs.
func ExactJSONNumber(token json.Number) (float64, bool) {
	value, valid := finiteJSONNumber(token)
	return value, valid && math.Abs(value) <= MaxExactNumber
}

func finiteJSONNumber(token json.Number) (float64, bool) {
	value, err := token.Float64()
	return value, err == nil && !math.IsNaN(value) && !math.IsInf(value, 0) && json.Valid([]byte(token))
}

// NormalizeScalar converts Go scalar types to the SDK's JSON context values.
func NormalizeScalar(value any) (any, bool) {
	if token, ok := value.(json.Number); ok {
		return string(token), true
	}
	value, ok := EvaluationScalar(value)
	switch n := value.(type) {
	case int64:
		value = float64(n)
	case uint64:
		value = float64(n)
	}
	return value, ok
}

// EvaluationScalar validates scalars while preserving numeric context values.
func EvaluationScalar(value any) (any, bool) {
	if value == nil {
		return nil, true
	}
	if n, ok := value.(json.Number); ok {
		_, valid := finiteJSONNumber(n)
		return n, valid
	}
	v := reflect.ValueOf(value)
	switch v.Kind() {
	case reflect.String:
		return v.String(), true
	case reflect.Bool:
		return v.Bool(), true
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return v.Int(), true
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		return v.Uint(), true
	case reflect.Float32, reflect.Float64:
		n := v.Float()
		return n, !math.IsNaN(n) && !math.IsInf(n, 0)
	default:
		return nil, false
	}
}

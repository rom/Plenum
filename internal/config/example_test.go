package config

import (
	"fmt"
	"reflect"
	"testing"
)

// The example configuration says it lists every key with its default, so
// loading it must give the built-in defaults. An empty list or map in the
// example and an unset one in the defaults mean the same.
func TestExampleConfigMatchesDefaults(t *testing.T) {
	ex, err := Load("../../config/plenum.example.yaml")
	if err != nil {
		t.Fatalf("load example: %v", err)
	}
	def, err := Load("")
	if err != nil {
		t.Fatalf("defaults: %v", err)
	}
	var diffs []string
	configDiff("config", reflect.ValueOf(ex), reflect.ValueOf(def), &diffs)
	for _, d := range diffs {
		t.Errorf("config/plenum.example.yaml differs from the defaults: %s", d)
	}
}

func configDiff(path string, a, b reflect.Value, out *[]string) {
	switch a.Kind() {
	case reflect.Ptr, reflect.Interface:
		if a.IsNil() || b.IsNil() {
			if a.IsNil() != b.IsNil() {
				*out = append(*out, path+": set in one, unset in the other")
			}
			return
		}
		configDiff(path, a.Elem(), b.Elem(), out)
	case reflect.Struct:
		for i := 0; i < a.NumField(); i++ {
			configDiff(path+"."+a.Type().Field(i).Name, a.Field(i), b.Field(i), out)
		}
	case reflect.Slice, reflect.Map:
		if a.Len() == 0 && b.Len() == 0 {
			return
		}
		if !reflect.DeepEqual(a.Interface(), b.Interface()) {
			*out = append(*out, fmt.Sprintf("%s: %v, default %v", path, a.Interface(), b.Interface()))
		}
	default:
		if !reflect.DeepEqual(a.Interface(), b.Interface()) {
			*out = append(*out, fmt.Sprintf("%s: %v, default %v", path, a.Interface(), b.Interface()))
		}
	}
}

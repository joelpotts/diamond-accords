package engine

import (
	"fmt"
	"maps"
	"os"
	"reflect"
	"sync"
	"testing"

	"go.yaml.in/yaml/v3"
)

// testConstants decodes the committed config/sim.yaml. The engine itself
// never reads files; tests may. (This can't use internal/config/simcfg,
// which imports this package.) internal/config/simcfg tests the loader.
var testConstants = sync.OnceValue(func() Constants {
	data, err := os.ReadFile("../../config/sim.yaml")
	if err != nil {
		panic(err)
	}
	var c Constants
	if err := yaml.Unmarshal(data, &c); err != nil {
		panic(err)
	}
	if err := c.Validate(); err != nil {
		panic(err)
	}
	return c
})

// cloneConstants copies c deeply enough to edit (the outcome table is a
// slice).
func cloneConstants(c Constants) Constants {
	c.BIP.Outcomes = append([]OutcomeRow(nil), c.BIP.Outcomes...)
	c.Params = maps.Clone(c.Params)
	return c
}

// Changing any single constant changes the version. The test walks every
// field with reflection, so new fields are covered automatically.
func TestEveryConstantIsInTheVersion(t *testing.T) {
	c := cloneConstants(testConstants())
	base := Version(c)
	n := 0
	var sync []func() // write map copies back before computing the version
	check := func(path string) {
		n++
		for _, f := range sync {
			f()
		}
		if Version(c) == base {
			t.Errorf("changing %s did not change the version", path)
		}
	}
	var walk func(v reflect.Value, path string)
	walk = func(v reflect.Value, path string) {
		switch v.Kind() {
		case reflect.Struct:
			for i := range v.NumField() {
				walk(v.Field(i), path+"."+v.Type().Field(i).Name)
			}
		case reflect.Slice, reflect.Array:
			for i := range v.Len() {
				walk(v.Index(i), fmt.Sprintf("%s[%d]", path, i))
			}
		case reflect.Map:
			// Map values aren't addressable: edit a copy, written back by
			// check, then restore the original.
			for _, k := range v.MapKeys() {
				orig := v.MapIndex(k)
				cp := reflect.New(orig.Type()).Elem()
				cp.Set(orig)
				sync = append(sync, func() { v.SetMapIndex(k, cp) })
				walk(cp, fmt.Sprintf("%s[%v]", path, k))
				sync = sync[:len(sync)-1]
				v.SetMapIndex(k, orig)
			}
		case reflect.Float64:
			old := v.Float()
			v.SetFloat(old + 0.001)
			check(path)
			v.SetFloat(old)
		case reflect.Int:
			old := v.Int()
			v.SetInt(old + 1)
			check(path)
			v.SetInt(old)
		case reflect.String:
			old := v.String()
			v.SetString(old + "x")
			check(path)
			v.SetString(old)
		case reflect.Bool:
			old := v.Bool()
			v.SetBool(!old)
			check(path)
			v.SetBool(old)
		default:
			t.Fatalf("%s: unhandled kind %s; extend this test", path, v.Kind())
		}
	}
	// walk edits c in place through the pointer, then restores each field.
	walk(reflect.ValueOf(&c).Elem(), "Constants")
	if n < 150 {
		t.Errorf("only %d fields walked", n)
	}
	if Version(c) != base {
		t.Error("walk didn't restore the constants")
	}
}

func TestVersionIsStable(t *testing.T) {
	if Version(testConstants()) != Version(cloneConstants(testConstants())) {
		t.Error("equal constants, different versions")
	}
}

func TestOutcomeLookup(t *testing.T) {
	r := testConstants().BIP.Outcome("fly_ball", "barrel")
	if r.HR < 0.5 {
		t.Errorf("fly_ball/barrel = %+v", r)
	}
	if (BIPConstants{}).Outcome("x", "y") != (OutcomeRow{}) {
		t.Error("missing row should be zero")
	}
}

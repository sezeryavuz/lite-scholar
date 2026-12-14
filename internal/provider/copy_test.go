// SPDX-License-Identifier: Apache-2.0
package provider

import (
	"reflect"
	"testing"
)

// Inspect new nested fields as adapters evolve. Two consumers can finish
// using the same debit but must never be able to change each other's data.
func TestJoinedResultsIndependent(t *testing.T) {
	var source Response
	var fill func(reflect.Value)
	fill = func(v reflect.Value) {
		switch v.Kind() {
		case reflect.Struct:
			for i := 0; i < v.NumField(); i++ {
				fill(v.Field(i))
			}
		case reflect.Slice:
			v.Set(reflect.MakeSlice(v.Type(), 1, 1))
			fill(v.Index(0))
		case reflect.Pointer:
			v.Set(reflect.New(v.Type().Elem()))
			fill(v.Elem())
		case reflect.String:
			v.SetString("original")
		case reflect.Bool:
			v.SetBool(true)
		case reflect.Int, reflect.Int64:
			v.SetInt(7)
		case reflect.Uint8:
			v.SetUint(7)
		default:
			t.Fatal("inspect new mutable shape", v.Type())
		}
	}
	fill(reflect.ValueOf(&source).Elem())
	target := source.clone()
	if !reflect.DeepEqual(source, target) {
		t.Fatal("lost response fields")
	}
	var separate func(string, reflect.Value, reflect.Value)
	separate = func(path string, a, b reflect.Value) {
		switch a.Kind() {
		case reflect.Struct:
			for i := 0; i < a.NumField(); i++ {
				separate(path+"."+a.Type().Field(i).Name, a.Field(i), b.Field(i))
			}
		case reflect.Slice, reflect.Pointer:
			if a.Pointer() == b.Pointer() {
				t.Error("shared storage", path)
			}
			if a.Kind() == reflect.Pointer {
				separate(path, a.Elem(), b.Elem())
			} else {
				separate(path, a.Index(0), b.Index(0))
			}
		}
	}
	separate("response", reflect.ValueOf(source), reflect.ValueOf(target))
}

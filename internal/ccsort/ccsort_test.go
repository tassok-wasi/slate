package ccsort

import (
	"reflect"
	"testing"
)

func TestOrderNamesPairsHeadersBeforeImplementations(t *testing.T) {
	input := []string{"main.c", "util.cpp", "main.h", "util.hpp", "aaa.go", "zzz.go", "lonely.h"}
	got := OrderNames(input)
	want := []string{"main.h", "main.c", "util.hpp", "util.cpp", "aaa.go", "lonely.h", "zzz.go"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("OrderNames = %#v, want %#v", got, want)
	}
}

func TestOrderNamesMultipleImplementations(t *testing.T) {
	input := []string{"foo.cc", "foo.cpp", "foo.h", "foo.hpp", "foo.cxx"}
	got := OrderNames(input)
	want := []string{"foo.h", "foo.hpp", "foo.c", "foo.cc", "foo.cpp", "foo.cxx"}
	// foo.c is not present, so the expected result is headers then impls.
	want = []string{"foo.h", "foo.hpp", "foo.cc", "foo.cpp", "foo.cxx"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("OrderNames = %#v, want %#v", got, want)
	}
}

func TestOrderNamesCaseInsensitiveBase(t *testing.T) {
	input := []string{"Foo.CPP", "Foo.H", "other.H"}
	got := OrderNames(input)
	want := []string{"Foo.H", "Foo.CPP", "other.H"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("OrderNames = %#v, want %#v", got, want)
	}
}

func TestSortEntries(t *testing.T) {
	type item struct{ name string }
	items := []item{{"b.c"}, {"b.h"}, {"a.go"}}
	got := SortEntries(items, func(i item) string { return i.name })
	want := []item{{"b.h"}, {"b.c"}, {"a.go"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("SortEntries = %#v, want %#v", got, want)
	}
}

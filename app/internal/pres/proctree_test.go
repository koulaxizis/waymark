package pres

import (
	"slices"
	"testing"
)

func TestTreeOf(t *testing.T) {
	parents := map[int]int{10: 1, 11: 10, 12: 11, 20: 1, 13: 10}
	got := treeOf(10, parents)
	slices.Sort(got[1:])
	if want := []int{10, 11, 12, 13}; !slices.Equal(got, want) {
		t.Fatalf("treeOf = %v, want %v", got, want)
	}
	if got := treeOf(0, parents); got != nil {
		t.Fatalf("treeOf(0) = %v", got)
	}
	if got := treeOf(99, parents); !slices.Equal(got, []int{99}) {
		t.Fatalf("treeOf(99) = %v", got)
	}
}

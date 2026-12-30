package depgraph

import (
	"reflect"
	"testing"
)

func build(links ...[2]string) Graph {
	g := Graph{}
	for _, link := range links {
		g.Add(link[0], link[1])
	}
	return g
}

func TestLoops(t *testing.T) {
	tests := []struct {
		name string
		g    Graph
		want [][]string
	}{
		{"empty", build(), nil},
		{"chain", build([2]string{"A", "B"}, [2]string{"B", "C"}), nil},
		{"two and three", build([2]string{"D", "E"}, [2]string{"E", "D"}, [2]string{"A", "B"}, [2]string{"B", "C"}, [2]string{"C", "A"}, [2]string{"X", "A"}), [][]string{{"A", "B", "C"}, {"D", "E"}}},
		{"blocks itself", build([2]string{"A", "A"}), [][]string{{"A"}}},
	}
	for _, tt := range tests {
		if got := tt.g.Loops(); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s: %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestDeeperThan(t *testing.T) {
	// A-B-C-D is a chain of three links; X blocks a loop
	g := build([2]string{"A", "B"}, [2]string{"B", "C"}, [2]string{"C", "D"}, [2]string{"X", "Y"}, [2]string{"Y", "Z"}, [2]string{"Z", "Y"})
	for max, want := range map[int][]string{
		0: {"A", "B", "C", "X", "Y", "Z"},
		1: {"A", "B", "X", "Y", "Z"},
		2: {"A", "X", "Y", "Z"},
		3: {"X", "Y", "Z"},
		9: {"X", "Y", "Z"},
	} {
		if got := g.DeeperThan(max); !reflect.DeepEqual(got, want) {
			t.Errorf("DeeperThan(%d) = %v, want %v", max, got, want)
		}
	}
}

func TestAdd_IgnoresRepeats(t *testing.T) {
	g := Graph{}
	if !g.Add("A", "B") || g.Add("A", "B") || len(g["A"]) != 1 {
		t.Errorf("graph = %v", g)
	}
}

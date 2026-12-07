package weft

import (
	"errors"
	"iter"
	"testing"
)

func TestViewsPreserveIdentityClosureAndMultigraphFacts(t *testing.T) {
	g, err := NewGraph(
		[]Node{{ID: "a", ContentRef: ref("node")}, {ID: "b"}, {ID: "c"}},
		[]Edge{
			{ID: "loop", From: "a", To: "a", ContentRef: ref("loop")},
			{ID: "parallel-1", From: "a", To: "b"},
			{ID: "parallel-2", From: "a", To: "b"},
			{ID: "to-c", From: "b", To: "c"},
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	reversed := Reverse(g)
	if got := collect(reversed.NodeIDs()); !equalSets(got, map[NodeID]struct{}{"a": {}, "b": {}, "c": {}}) {
		t.Fatalf("reversed node IDs = %v", got)
	}
	for _, id := range []EdgeID{"loop", "parallel-1", "parallel-2", "to-c"} {
		if _, ok := reversed.LookupEdge(id); !ok {
			t.Fatalf("reverse omitted edge identity %q", id)
		}
	}
	reversedEdge, _ := reversed.LookupEdge("to-c")
	if reversedEdge.ID != "to-c" || reversedEdge.From != "c" || reversedEdge.To != "b" {
		t.Fatalf("reversed representation = %+v", reversedEdge)
	}
	loop, _ := reversed.LookupEdge("loop")
	if loop.From != "a" || loop.To != "a" {
		t.Fatalf("reversed self-loop = %+v", loop)
	}
	if got := collect(reversed.Outgoing("b")); !equalSets(got, map[EdgeID]struct{}{"parallel-1": {}, "parallel-2": {}}) {
		t.Fatalf("reversed outgoing(b) = %v", got)
	}

	filtered := Filter(g, func(n Node) bool { return n.ID != "c" }, nil)
	if _, ok := filtered.LookupEdge("to-c"); ok {
		t.Fatal("filter retained an edge whose endpoint node was filtered")
	}
	if got := collect(filtered.EdgeIDs()); !equalSets(got, map[EdgeID]struct{}{"loop": {}, "parallel-1": {}, "parallel-2": {}}) {
		t.Fatalf("filtered edge IDs = %v", got)
	}
	if got := collect(filtered.Outgoing("a")); !equalSets(got, map[EdgeID]struct{}{"loop": {}, "parallel-1": {}, "parallel-2": {}}) {
		t.Fatalf("filtered outgoing(a) = %v", got)
	}

	nodeIDs := []NodeID{"a", "b", "c"}
	edgeIDs := []EdgeID{"loop", "parallel-1", "parallel-2", "to-c"}
	subgraph := Subgraph(g, nodeIDs, edgeIDs)
	nodeIDs[1] = "changed"
	edgeIDs[0] = "changed"
	if _, ok := subgraph.LookupNode("b"); !ok {
		t.Fatal("subgraph selection changed when caller mutated node IDs")
	}
	if _, ok := subgraph.LookupEdge("loop"); !ok {
		t.Fatal("subgraph selection changed when caller mutated edge IDs")
	}
	closed := Subgraph(g, []NodeID{"a", "b"}, []EdgeID{"loop", "parallel-1", "parallel-2", "to-c"})
	if _, ok := closed.LookupEdge("to-c"); ok {
		t.Fatal("subgraph retained an edge whose target was not selected")
	}
	if got := collect(closed.EdgeIDs()); !equalSets(got, map[EdgeID]struct{}{"loop": {}, "parallel-1": {}, "parallel-2": {}}) {
		t.Fatalf("closed subgraph edge IDs = %v", got)
	}
}

func TestNestedViewsPreserveIdentityAndEndpointClosure(t *testing.T) {
	g, err := NewGraph(
		[]Node{{ID: "a"}, {ID: "b"}, {ID: "c"}},
		[]Edge{
			{ID: "ab", From: "a", To: "b"},
			{ID: "bc", From: "b", To: "c"},
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	view := Reverse(Subgraph(g, []NodeID{"a", "b"}, []EdgeID{"ab", "bc"}))
	view = Filter(view, nil, nil)

	if got, want := collect(view.NodeIDs()), map[NodeID]struct{}{"a": {}, "b": {}}; !equalSets(got, want) {
		t.Fatalf("nested view node IDs = %v, want %v", got, want)
	}
	if got, want := collect(view.EdgeIDs()), map[EdgeID]struct{}{"ab": {}}; !equalSets(got, want) {
		t.Fatalf("nested view edge IDs = %v, want %v", got, want)
	}
	edge, ok := view.LookupEdge("ab")
	if !ok || edge.ID != "ab" || edge.From != "b" || edge.To != "a" {
		t.Fatalf("nested view edge representation = %+v, found %v", edge, ok)
	}
	if _, ok := view.LookupEdge("bc"); ok {
		t.Fatal("nested view retained an edge whose endpoint is outside the subgraph")
	}
}

func TestViewsEarlyTermination(t *testing.T) {
	g, err := NewGraph(
		[]Node{{ID: "a"}, {ID: "b"}, {ID: "c"}},
		[]Edge{{ID: "ab", From: "a", To: "b"}, {ID: "ac", From: "a", To: "c"}, {ID: "ba", From: "b", To: "a"}},
	)
	if err != nil {
		t.Fatal(err)
	}
	observations := map[string]Observation{
		"snapshot": g,
		"filter":   Filter(g, nil, nil),
		"reverse":  Reverse(g),
		"subgraph": Subgraph(g, []NodeID{"a", "b", "c"}, []EdgeID{"ab", "ac", "ba"}),
	}
	composed, err := Compose([]Observation{g})
	if err != nil {
		t.Fatal(err)
	}
	observations["compose"] = composed
	for name, observation := range observations {
		for _, test := range []struct {
			name string
			seq  iter.Seq[string]
		}{
			{"nodes", stringifyIDs(observation.NodeIDs())},
			{"edges", stringifyIDs(observation.EdgeIDs())},
			{"outgoing", stringifyIDs(observation.Outgoing("a"))},
			{"incoming", stringifyIDs(observation.Incoming("a"))},
		} {
			t.Run(name+"/"+test.name, func(t *testing.T) {
				count := 0
				for range test.seq {
					count++
					break
				}
				if count != 1 {
					t.Fatalf("yield count after break = %d, want 1", count)
				}
			})
		}
	}
}

func stringifyIDs[T ~string](seq iter.Seq[T]) iter.Seq[string] {
	return func(yield func(string) bool) {
		for id := range seq {
			if !yield(string(id)) {
				return
			}
		}
	}
}

type duplicateObservation struct{ Snapshot }

func (g duplicateObservation) NodeIDs() iter.Seq[NodeID] {
	return func(yield func(NodeID) bool) {
		for id := range g.Snapshot.NodeIDs() {
			if !yield(id) || !yield(id) {
				return
			}
		}
	}
}

func (g duplicateObservation) EdgeIDs() iter.Seq[EdgeID] {
	return func(yield func(EdgeID) bool) {
		for id := range g.Snapshot.EdgeIDs() {
			if !yield(id) || !yield(id) {
				return
			}
		}
	}
}

func countYields[T comparable](seq iter.Seq[T]) map[T]int {
	counts := make(map[T]int)
	for value := range seq {
		counts[value]++
	}
	return counts
}

func equalCounts[T comparable](left, right map[T]int) bool {
	if len(left) != len(right) {
		return false
	}
	for value, count := range left {
		if right[value] != count {
			return false
		}
	}
	return true
}

func TestComposeCoalescesEquivalentFactsAndDuplicateYields(t *testing.T) {
	first, err := NewGraph(
		[]Node{{ID: "a", ContentRef: ref("same")}, {ID: "b"}},
		[]Edge{{ID: "e", From: "a", To: "b", ContentRef: ref("edge")}},
	)
	if err != nil {
		t.Fatal(err)
	}
	second, err := NewGraph(
		[]Node{{ID: "a", ContentRef: ref("same")}, {ID: "b"}},
		[]Edge{{ID: "e", From: "a", To: "b", ContentRef: ref("edge")}},
	)
	if err != nil {
		t.Fatal(err)
	}
	composed, err := Compose([]Observation{duplicateObservation{first}, duplicateObservation{second}})
	if err != nil {
		t.Fatal(err)
	}
	if got := countYields(composed.NodeIDs()); !equalCounts(got, map[NodeID]int{"a": 1, "b": 1}) {
		t.Fatalf("composed node IDs = %v", got)
	}
	if got := countYields(composed.EdgeIDs()); !equalCounts(got, map[EdgeID]int{"e": 1}) {
		t.Fatalf("composed edge IDs = %v", got)
	}
	if got := countYields(composed.Outgoing("a")); !equalCounts(got, map[EdgeID]int{"e": 1}) {
		t.Fatalf("composed outgoing(a) = %v", got)
	}
	if got := countYields(composed.Incoming("b")); !equalCounts(got, map[EdgeID]int{"e": 1}) {
		t.Fatalf("composed incoming(b) = %v", got)
	}
	if _, err := Compose(nil); err != nil {
		t.Fatalf("empty composition: %v", err)
	}
}

func TestComposeRejectsConflictsAndMissingEndpoints(t *testing.T) {
	base, err := NewGraph([]Node{{ID: "a"}, {ID: "b"}, {ID: "c"}}, []Edge{{ID: "e", From: "a", To: "b"}})
	if err != nil {
		t.Fatal(err)
	}
	nodeConflict, err := NewGraph([]Node{{ID: "a", ContentRef: ref("different")}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Compose([]Observation{base, nodeConflict}); !errors.Is(err, ErrConflictingRepresentation) {
		t.Fatalf("node conflict error = %v", err)
	}
	edgeConflict, err := NewGraph([]Node{{ID: "a"}, {ID: "b"}, {ID: "c"}}, []Edge{{ID: "e", From: "c", To: "a"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Compose([]Observation{base, edgeConflict}); !errors.Is(err, ErrConflictingRepresentation) {
		t.Fatalf("edge conflict error = %v", err)
	}
	missingEndpoint, err := NewGraph([]Node{{ID: "x"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	broken := incompleteObservation{Observation: missingEndpoint, edge: Edge{ID: "dangling", From: "x", To: "absent"}}
	if _, err := Compose([]Observation{broken}); !errors.Is(err, ErrMissingNode) {
		t.Fatalf("missing endpoint error = %v", err)
	}
	if _, err := Compose([]Observation{nil}); !errors.Is(err, ErrNilObservation) {
		t.Fatalf("nil input error = %v", err)
	}
}

type incompleteObservation struct {
	Observation
	edge Edge
}

func (g incompleteObservation) EdgeIDs() iter.Seq[EdgeID] {
	return func(yield func(EdgeID) bool) { yield(g.edge.ID) }
}

func (g incompleteObservation) LookupEdge(id EdgeID) (Edge, bool) {
	return g.edge, id == g.edge.ID
}

func TestComposeContentReferenceValueEqualityAndExplicitInputs(t *testing.T) {
	withoutRef, err := NewGraph([]Node{{ID: "n"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	withEmptyRef, err := NewGraph([]Node{{ID: "n", ContentRef: ref("")}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Compose([]Observation{withoutRef, withEmptyRef}); !errors.Is(err, ErrConflictingRepresentation) {
		t.Fatalf("nil/non-nil content reference conflict = %v", err)
	}
	left, err := NewGraph([]Node{{ID: "n", ContentRef: ref("same")}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	right, err := NewGraph([]Node{{ID: "n", ContentRef: ref("same")}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	otherState, err := NewGraph([]Node{{ID: "n", ContentRef: ref("different")}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Compose([]Observation{left, right}); err != nil {
		t.Fatalf("equal content-reference values conflict: %v", err)
	}
	if _, err := Compose([]Observation{otherState}); err != nil {
		t.Fatalf("an unrelated representation conflicts outside its explicit composition: %v", err)
	}
}

func TestViewInputsRemainStableSnapshots(t *testing.T) {
	old, err := NewGraph([]Node{{ID: "n", ContentRef: ref("old")}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	newer, err := NewGraph([]Node{{ID: "n", ContentRef: ref("new")}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	view := Filter(old, nil, nil)
	inputs := []Observation{old}
	composed, err := Compose(inputs)
	if err != nil {
		t.Fatal(err)
	}
	inputs[0] = newer
	node, ok := view.LookupNode("n")
	if !ok || node.ContentRef == nil || *node.ContentRef != "old" {
		t.Fatalf("view changed after caller selected a new snapshot: node=%+v found=%v", node, ok)
	}
	node, ok = composed.LookupNode("n")
	if !ok || node.ContentRef == nil || *node.ContentRef != "old" {
		t.Fatalf("composition input slice was not pinned: node=%+v found=%v", node, ok)
	}
}

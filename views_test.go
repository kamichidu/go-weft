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

func TestNestedViewLookupsReturnDetachedRepresentations(t *testing.T) {
	base, err := NewGraph(
		[]Node{{ID: "a", ContentRef: ref("node-a")}, {ID: "b", ContentRef: ref("node-b")}},
		[]Edge{{ID: "e", From: "a", To: "b", ContentRef: ref("edge")}},
	)
	if err != nil {
		t.Fatal(err)
	}
	view := Filter(Reverse(Subgraph(base, []NodeID{"a", "b"}, []EdgeID{"e"})), nil, nil)

	node, ok := view.LookupNode("a")
	if !ok || node.ContentRef == nil {
		t.Fatalf("nested node lookup = %+v, found %v", node, ok)
	}
	node.ID = "changed"
	*node.ContentRef = "changed node content"
	edge, ok := view.LookupEdge("e")
	if !ok || edge.ContentRef == nil {
		t.Fatalf("nested edge lookup = %+v, found %v", edge, ok)
	}
	edge.From = "changed"
	*edge.ContentRef = "changed edge content"

	node, _ = view.LookupNode("a")
	if node.ID != "a" || *node.ContentRef != "node-a" {
		t.Fatalf("nested node lookup changed after caller mutation: %+v", node)
	}
	edge, _ = view.LookupEdge("e")
	if edge.ID != "e" || edge.From != "b" || edge.To != "a" || *edge.ContentRef != "edge" {
		t.Fatalf("nested edge lookup changed after caller mutation: %+v", edge)
	}
	baseNode, _ := base.LookupNode("a")
	baseEdge, _ := base.LookupEdge("e")
	if *baseNode.ContentRef != "node-a" || baseEdge.From != "a" || baseEdge.To != "b" || *baseEdge.ContentRef != "edge" {
		t.Fatalf("nested mutation reached base snapshot: node=%+v edge=%+v", baseNode, baseEdge)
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

type observationCounts struct {
	edgeIDs         int
	outgoing        int
	incoming        int
	outgoingYielded int
	incomingYielded int
}

type countedObservation struct {
	Observation
	counts *observationCounts
}

func (g countedObservation) EdgeIDs() iter.Seq[EdgeID] {
	g.counts.edgeIDs++
	return g.Observation.EdgeIDs()
}

func (g countedObservation) Outgoing(id NodeID) iter.Seq[EdgeID] {
	g.counts.outgoing++
	return func(yield func(EdgeID) bool) {
		for edgeID := range g.Observation.Outgoing(id) {
			g.counts.outgoingYielded++
			if !yield(edgeID) {
				return
			}
		}
	}
}

func (g countedObservation) Incoming(id NodeID) iter.Seq[EdgeID] {
	g.counts.incoming++
	return func(yield func(EdgeID) bool) {
		for edgeID := range g.Observation.Incoming(id) {
			g.counts.incomingYielded++
			if !yield(edgeID) {
				return
			}
		}
	}
}

func (g *observationCounts) reset() { *g = observationCounts{} }

func TestViewAdjacencyDelegationAndFiltering(t *testing.T) {
	base, err := NewGraph(
		[]Node{{ID: "a"}, {ID: "b"}, {ID: "c"}, {ID: "d"}},
		[]Edge{
			{ID: "skip", From: "a", To: "b"},
			{ID: "keep", From: "a", To: "c"},
			{ID: "late", From: "a", To: "d"},
			{ID: "back", From: "b", To: "a"},
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	counts := &observationCounts{}
	input := countedObservation{Observation: base, counts: counts}

	filtered := Filter(input, nil, func(edge Edge) bool { return edge.ID == "keep" })
	if got := collect(filtered.Outgoing("a")); !equalSets(got, map[EdgeID]struct{}{"keep": {}}) {
		t.Fatalf("filtered outgoing(a) = %v", got)
	}
	if counts.outgoing != 1 || counts.outgoingYielded != 3 || counts.edgeIDs != 0 {
		t.Fatalf("filter outgoing calls = %+v, want adjacency scan without EdgeIDs", counts)
	}
	counts.reset()
	if got := collect(filtered.Incoming("a")); len(got) != 0 {
		t.Fatalf("filtered incoming(a) = %v, want no accepted edge", got)
	}
	if counts.incoming != 1 || counts.incomingYielded != 1 || counts.edgeIDs != 0 {
		t.Fatalf("filter incoming calls = %+v, want adjacency scan without EdgeIDs", counts)
	}

	counts.reset()
	for range filtered.Outgoing("a") {
		break
	}
	if counts.outgoingYielded != 2 {
		t.Fatalf("filter inspected %d outgoing candidates after break, want 2 (one rejected, one yielded)", counts.outgoingYielded)
	}

	counts.reset()
	reversed := Reverse(input)
	if got := collect(reversed.Outgoing("b")); !equalSets(got, map[EdgeID]struct{}{"skip": {}}) {
		t.Fatalf("reverse outgoing(b) = %v", got)
	}
	if counts.incoming != 1 || counts.outgoing != 0 || counts.edgeIDs != 0 {
		t.Fatalf("reverse outgoing calls = %+v, want wrapped Incoming", counts)
	}
	counts.reset()
	if got := collect(reversed.Incoming("a")); !equalSets(got, map[EdgeID]struct{}{"skip": {}, "keep": {}, "late": {}}) {
		t.Fatalf("reverse incoming(a) = %v", got)
	}
	if counts.outgoing != 1 || counts.incoming != 0 || counts.edgeIDs != 0 {
		t.Fatalf("reverse incoming calls = %+v, want wrapped Outgoing", counts)
	}
}

func TestComposeAdjacencyUnionDeduplicatesAndStopsEarly(t *testing.T) {
	first, err := NewGraph(
		[]Node{{ID: "a"}, {ID: "b"}, {ID: "c"}, {ID: "d"}},
		[]Edge{{ID: "shared", From: "a", To: "b"}, {ID: "first-only", From: "a", To: "c"}},
	)
	if err != nil {
		t.Fatal(err)
	}
	second, err := NewGraph(
		[]Node{{ID: "a"}, {ID: "b"}, {ID: "c"}, {ID: "d"}},
		[]Edge{{ID: "shared", From: "a", To: "b"}, {ID: "second-only", From: "a", To: "d"}},
	)
	if err != nil {
		t.Fatal(err)
	}
	firstCounts, secondCounts := &observationCounts{}, &observationCounts{}
	input1 := countedObservation{Observation: first, counts: firstCounts}
	input2 := countedObservation{Observation: second, counts: secondCounts}
	composed, err := Compose([]Observation{input1, input2})
	if err != nil {
		t.Fatal(err)
	}
	firstCounts.reset()
	secondCounts.reset()
	if got := countYields(composed.Outgoing("a")); !equalCounts(got, map[EdgeID]int{"shared": 1, "first-only": 1, "second-only": 1}) {
		t.Fatalf("composed outgoing(a) = %v", got)
	}
	if firstCounts.outgoing != 1 || secondCounts.outgoing != 1 || firstCounts.edgeIDs != 0 || secondCounts.edgeIDs != 0 {
		t.Fatalf("composition outgoing calls = first %+v, second %+v", firstCounts, secondCounts)
	}
	firstCounts.reset()
	secondCounts.reset()
	if got := countYields(composed.Incoming("b")); !equalCounts(got, map[EdgeID]int{"shared": 1}) {
		t.Fatalf("composed incoming(b) = %v", got)
	}
	if firstCounts.incoming != 1 || secondCounts.incoming != 1 || firstCounts.edgeIDs != 0 || secondCounts.edgeIDs != 0 {
		t.Fatalf("composition incoming calls = first %+v, second %+v", firstCounts, secondCounts)
	}
	firstCounts.reset()
	secondCounts.reset()
	for range composed.Outgoing("a") {
		break
	}
	if firstCounts.outgoing != 1 || firstCounts.outgoingYielded != 1 || secondCounts.outgoing != 0 || firstCounts.edgeIDs != 0 || secondCounts.edgeIDs != 0 {
		t.Fatalf("composition did not stop at first yielded adjacency: first %+v, second %+v", firstCounts, secondCounts)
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
	composed, err := Compose([]Observation{first, second})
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

func TestComposeRejectsConflicts(t *testing.T) {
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
	if _, err := Compose([]Observation{nil}); !errors.Is(err, ErrNilObservation) {
		t.Fatalf("nil input error = %v", err)
	}
}

func TestComposeRejectsReverseRepresentationConflict(t *testing.T) {
	base, err := NewGraph([]Node{{ID: "a"}, {ID: "b"}}, []Edge{{ID: "e", From: "a", To: "b"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Compose([]Observation{base, Reverse(base)}); !errors.Is(err, ErrConflictingRepresentation) {
		t.Fatalf("original and reversed edge representations error = %v", err)
	}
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

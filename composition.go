package weft

import (
	"errors"
	"fmt"
	"iter"
)

var (
	// ErrConflictingRepresentation identifies different representations of
	// one typed identity among explicit composition inputs.
	ErrConflictingRepresentation = errors.New("conflicting graph representation")
	// ErrNilObservation identifies a nil input to Compose.
	ErrNilObservation = errors.New("nil graph observation")
	// ErrInvalidObservation identifies an enumeration/lookup mismatch in a
	// composition input.
	ErrInvalidObservation = errors.New("inconsistent graph observation")
)

// Compose creates a lazy observation over an explicit slice of graph inputs.
// Equivalent representations of the same typed identity coalesce; conflicts
// and edges with missing endpoint nodes are rejected before the observation is
// returned. An empty input slice produces an empty observation.
//
// Validation enumerates each input and performs one lookup per enumerated
// identity. Its elapsed time depends on the lookup costs of the input
// observations, and it uses transient O(V+E) representation state across the
// inputs. This validation is required to detect representation conflicts and
// endpoint closure violations before exposing a valid observation. The
// validation state is discarded afterward; the returned observation retains
// no graph copy or lookup indexes and resolves lookups and adjacency lazily by
// scanning its inputs. The input observations must keep all facts stable and
// internally consistent for as long as the returned observation is used.
// Custom Observation implementations must satisfy that contract. Enumeration
// order is unspecified.
func Compose(inputs []Observation) (Observation, error) {
	graphs := append([]Observation(nil), inputs...)
	for i, graph := range graphs {
		if graph == nil {
			return nil, fmt.Errorf("%w: input %d", ErrNilObservation, i)
		}
	}

	nodes := make(map[NodeID]Node)
	for graphIndex, graph := range graphs {
		for id := range graph.NodeIDs() {
			node, ok := graph.LookupNode(id)
			if !ok || node.ID != id {
				return nil, fmt.Errorf("%w: input %d enumerated node %q without matching lookup", ErrInvalidObservation, graphIndex, id)
			}
			if previous, exists := nodes[id]; exists {
				if !sameNode(previous, node) {
					return nil, fmt.Errorf("%w: node %q", ErrConflictingRepresentation, id)
				}
			} else {
				nodes[id] = cloneNode(node)
			}
		}
	}

	edges := make(map[EdgeID]Edge)
	for graphIndex, graph := range graphs {
		for id := range graph.EdgeIDs() {
			edge, ok := graph.LookupEdge(id)
			if !ok || edge.ID != id {
				return nil, fmt.Errorf("%w: input %d enumerated edge %q without matching lookup", ErrInvalidObservation, graphIndex, id)
			}
			if previous, exists := edges[id]; exists {
				if !sameEdge(previous, edge) {
					return nil, fmt.Errorf("%w: edge %q", ErrConflictingRepresentation, id)
				}
			} else {
				edges[id] = cloneEdge(edge)
			}
		}
	}
	for id, edge := range edges {
		if _, ok := nodes[edge.From]; !ok {
			return nil, fmt.Errorf("%w: edge %q source %q", ErrMissingNode, id, edge.From)
		}
		if _, ok := nodes[edge.To]; !ok {
			return nil, fmt.Errorf("%w: edge %q target %q", ErrMissingNode, id, edge.To)
		}
	}

	return composedObservation{graphs: graphs}, nil
}

func sameNode(a, b Node) bool {
	return a.ID == b.ID && sameContentRef(a.ContentRef, b.ContentRef)
}

func sameEdge(a, b Edge) bool {
	return a.ID == b.ID && a.From == b.From && a.To == b.To && sameContentRef(a.ContentRef, b.ContentRef)
}

func sameContentRef(a, b *ContentRef) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

type composedObservation struct {
	graphs []Observation
}

func (g composedObservation) NodeIDs() iter.Seq[NodeID] {
	return func(yield func(NodeID) bool) {
		seen := make(map[NodeID]struct{})
		for _, graph := range g.graphs {
			for id := range graph.NodeIDs() {
				if _, ok := seen[id]; ok {
					continue
				}
				seen[id] = struct{}{}
				if !yield(id) {
					return
				}
			}
		}
	}
}

func (g composedObservation) EdgeIDs() iter.Seq[EdgeID] {
	return func(yield func(EdgeID) bool) {
		seen := make(map[EdgeID]struct{})
		for _, graph := range g.graphs {
			for id := range graph.EdgeIDs() {
				if _, ok := seen[id]; ok {
					continue
				}
				seen[id] = struct{}{}
				if !yield(id) {
					return
				}
			}
		}
	}
}

func (g composedObservation) LookupNode(id NodeID) (Node, bool) {
	for _, graph := range g.graphs {
		if node, ok := graph.LookupNode(id); ok {
			return cloneNode(node), true
		}
	}
	return Node{}, false
}

func (g composedObservation) LookupEdge(id EdgeID) (Edge, bool) {
	for _, graph := range g.graphs {
		if edge, ok := graph.LookupEdge(id); ok {
			return cloneEdge(edge), true
		}
	}
	return Edge{}, false
}

func (g composedObservation) Outgoing(id NodeID) iter.Seq[EdgeID] {
	return edgeIDsAt(g, id, true)
}

func (g composedObservation) Incoming(id NodeID) iter.Seq[EdgeID] {
	return edgeIDsAt(g, id, false)
}

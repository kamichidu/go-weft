// Package weft provides a small directed graph with immutable published
// observations.
package weft

import (
	"errors"
	"fmt"
	"iter"
)

// NodeID and EdgeID are separate, independently scoped identity types. Callers
// supply values that are globally scoped within the corresponding identity
// type. Equal values of the same type denote the same identity across graph
// states, while that identity's graph-relative representation may differ.
type NodeID string
type EdgeID string

// ContentRef is an opaque reference to externally owned immutable content.
// Weft neither stores nor resolves the referenced bytes; applications own the
// referenced content and its lifecycle.
type ContentRef string

// Node is a graph-relative representation of a node identity. Its ContentRef,
// when present, refers to content owned and managed by the application.
type Node struct {
	ID         NodeID
	ContentRef *ContentRef
}

// Edge is a graph-relative directed representation of an edge identity. Its
// endpoints and ContentRef may differ between graph observations that contain
// the same identity. The application owns and manages referenced content.
type Edge struct {
	ID         EdgeID
	From       NodeID
	To         NodeID
	ContentRef *ContentRef
}

// Observation is the read contract for one selected graph. An observation
// exposes the full graph facts selected for an operation; those facts remain
// stable for the observation's lifetime and use. NodeIDs and EdgeIDs enumerate
// the represented identities, and lookups report their representations.
// Outgoing and Incoming yield exactly the represented edges whose source or
// target, respectively, is the queried node. Enumeration order is unspecified.
// All iterators stop when yield returns false. A successful lookup returns
// caller-owned representation data: optional ContentRef pointers and their
// values are detached from the observation, so mutating a returned value does
// not affect internal state or later lookups. Custom Observation
// implementations must honor these stability, consistency, adjacency, and
// ownership guarantees.
type Observation interface {
	NodeIDs() iter.Seq[NodeID]
	EdgeIDs() iter.Seq[EdgeID]
	LookupNode(NodeID) (Node, bool)
	LookupEdge(EdgeID) (Edge, bool)
	Outgoing(NodeID) iter.Seq[EdgeID]
	Incoming(NodeID) iter.Seq[EdgeID]
}

// Snapshot is an immutable graph observation. Its zero value is an empty
// graph. Its facts remain stable for its lifetime, and concurrent reads are
// safe. Callers select a Snapshot or Observation at an operation boundary.
type Snapshot struct {
	state *graphState
}

type graphState struct {
	nodes    map[NodeID]Node
	edges    map[EdgeID]Edge
	outgoing map[NodeID][]EdgeID
	incoming map[NodeID][]EdgeID
}

var (
	ErrDuplicateNode = errors.New("duplicate node ID")
	ErrDuplicateEdge = errors.New("duplicate edge ID")
	ErrMissingNode   = errors.New("edge endpoint node does not exist")
)

// NewGraph constructs a graph from node and edge representations. The input
// slices and optional references are copied. Every edge endpoint must occur in
// nodes; parallel edges and self-loops are allowed.
func NewGraph(nodes []Node, edges []Edge) (Snapshot, error) {
	s := &graphState{
		nodes:    make(map[NodeID]Node, len(nodes)),
		edges:    make(map[EdgeID]Edge, len(edges)),
		outgoing: make(map[NodeID][]EdgeID, len(nodes)),
		incoming: make(map[NodeID][]EdgeID, len(nodes)),
	}
	for _, node := range nodes {
		if _, exists := s.nodes[node.ID]; exists {
			return Snapshot{}, fmt.Errorf("%w: %q", ErrDuplicateNode, node.ID)
		}
		s.nodes[node.ID] = cloneNode(node)
	}
	for _, edge := range edges {
		if _, exists := s.edges[edge.ID]; exists {
			return Snapshot{}, fmt.Errorf("%w: %q", ErrDuplicateEdge, edge.ID)
		}
		if _, exists := s.nodes[edge.From]; !exists {
			return Snapshot{}, fmt.Errorf("%w: %q: %q", ErrMissingNode, edge.ID, edge.From)
		}
		if _, exists := s.nodes[edge.To]; !exists {
			return Snapshot{}, fmt.Errorf("%w: %q: %q", ErrMissingNode, edge.ID, edge.To)
		}
		stored := cloneEdge(edge)
		s.edges[edge.ID] = stored
		s.outgoing[edge.From] = append(s.outgoing[edge.From], edge.ID)
		s.incoming[edge.To] = append(s.incoming[edge.To], edge.ID)
	}
	return Snapshot{state: s}, nil
}

func cloneRef(ref *ContentRef) *ContentRef {
	if ref == nil {
		return nil
	}
	value := *ref
	return &value
}

func cloneNode(node Node) Node {
	node.ContentRef = cloneRef(node.ContentRef)
	return node
}

func cloneEdge(edge Edge) Edge {
	edge.ContentRef = cloneRef(edge.ContentRef)
	return edge
}

func (g Snapshot) graph() *graphState {
	if g.state == nil {
		return &graphState{}
	}
	return g.state
}

// NodeIDs yields the graph's node identities. Enumeration stops when yield
// returns false.
func (g Snapshot) NodeIDs() iter.Seq[NodeID] {
	return func(yield func(NodeID) bool) {
		for id := range g.graph().nodes {
			if !yield(id) {
				return
			}
		}
	}
}

// EdgeIDs yields the graph's edge identities. Enumeration stops when yield
// returns false.
func (g Snapshot) EdgeIDs() iter.Seq[EdgeID] {
	return func(yield func(EdgeID) bool) {
		for id := range g.graph().edges {
			if !yield(id) {
				return
			}
		}
	}
}

// LookupNode returns a copy of the node representation for id.
func (g Snapshot) LookupNode(id NodeID) (Node, bool) {
	node, ok := g.graph().nodes[id]
	if !ok {
		return Node{}, false
	}
	return cloneNode(node), true
}

// LookupEdge returns a copy of the edge representation for id.
func (g Snapshot) LookupEdge(id EdgeID) (Edge, bool) {
	edge, ok := g.graph().edges[id]
	if !ok {
		return Edge{}, false
	}
	return cloneEdge(edge), true
}

// Outgoing yields IDs of edges whose source is id. Enumeration stops when
// yield returns false.
func (g Snapshot) Outgoing(id NodeID) iter.Seq[EdgeID] {
	return func(yield func(EdgeID) bool) {
		for _, edgeID := range g.graph().outgoing[id] {
			if !yield(edgeID) {
				return
			}
		}
	}
}

// Incoming yields IDs of edges whose target is id. Enumeration stops when
// yield returns false.
func (g Snapshot) Incoming(id NodeID) iter.Seq[EdgeID] {
	return func(yield func(EdgeID) bool) {
		for _, edgeID := range g.graph().incoming[id] {
			if !yield(edgeID) {
				return
			}
		}
	}
}

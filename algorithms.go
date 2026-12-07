package weft

import (
	"errors"
	"fmt"
	"iter"
)

// ErrNodeNotFound indicates an identity is absent from an observation.
var ErrNodeNotFound = errors.New("node not found in observation")

func missingNode(id NodeID) error {
	return fmt.Errorf("%w: %q", ErrNodeNotFound, id)
}

// Reachable reports whether target can be reached from start by following
// directed edges in observation. A missing start returns ErrNodeNotFound; a
// missing target returns false. The search stops when target is discovered.
// Its work is proportional to the visited nodes and outgoing edges examined,
// plus the costs of the observation's lookups and adjacency iterators. Views
// may perform additional work to provide those facts.
func Reachable(observation Observation, start, target NodeID) (bool, error) {
	if observation == nil {
		return false, ErrNilObservation
	}
	if _, ok := observation.LookupNode(start); !ok {
		return false, missingNode(start)
	}
	if start == target {
		return true, nil
	}

	found := walkBreadthFirst(observation, start, func(NodeID) bool { return true }, func(node NodeID) bool {
		return node == target
	})
	return found, nil
}

// BreadthFirst returns a sequence that visits start first, followed by nodes
// in breadth-first queue order. Among nodes at the same distance, order
// follows the observation's Outgoing iterator; Observation does not otherwise
// promise an enumeration order. A missing start returns ErrNodeNotFound before
// the sequence is returned. Returning false from yield stops traversal.
// Traversal work is proportional to visited nodes and outgoing edges examined,
// plus the costs of the observation's lookups and adjacency iterators. Views
// may perform additional work to provide those facts.
func BreadthFirst(observation Observation, start NodeID) (iter.Seq[NodeID], error) {
	if observation == nil {
		return nil, ErrNilObservation
	}
	if _, ok := observation.LookupNode(start); !ok {
		return nil, missingNode(start)
	}
	return func(yield func(NodeID) bool) {
		walkBreadthFirst(observation, start, yield, nil)
	}, nil
}

// InDegree returns the number of incoming edge identities for node. Parallel
// edges are counted separately, and a self-loop contributes one incoming edge.
// A missing node returns ErrNodeNotFound. Work follows the observation's
// Incoming iterator costs.
func InDegree(observation Observation, node NodeID) (int, error) {
	if observation == nil {
		return 0, ErrNilObservation
	}
	if _, ok := observation.LookupNode(node); !ok {
		return 0, missingNode(node)
	}
	degree := 0
	for range observation.Incoming(node) {
		degree++
	}
	return degree, nil
}

// OutDegree returns the number of outgoing edge identities for node. Parallel
// edges are counted separately, and a self-loop contributes one outgoing edge.
// A missing node returns ErrNodeNotFound. Work follows the observation's
// Outgoing iterator costs.
func OutDegree(observation Observation, node NodeID) (int, error) {
	if observation == nil {
		return 0, ErrNilObservation
	}
	if _, ok := observation.LookupNode(node); !ok {
		return 0, missingNode(node)
	}
	degree := 0
	for range observation.Outgoing(node) {
		degree++
	}
	return degree, nil
}

// walkBreadthFirst visits each reachable node once and returns when yield
// declines a node. Nodes are marked when enqueued, so cycles and parallel edges
// cannot enqueue a node repeatedly.
func walkBreadthFirst(observation Observation, start NodeID, yield func(NodeID) bool, discovered func(NodeID) bool) bool {
	seen := map[NodeID]struct{}{start: {}}
	queue := []NodeID{start}
	for head := 0; head < len(queue); head++ {
		node := queue[head]
		if !yield(node) {
			return false
		}
		for edgeID := range observation.Outgoing(node) {
			edge, _ := observation.LookupEdge(edgeID)
			if _, ok := seen[edge.To]; ok {
				continue
			}
			seen[edge.To] = struct{}{}
			if discovered != nil && discovered(edge.To) {
				return true
			}
			queue = append(queue, edge.To)
		}
	}
	return false
}

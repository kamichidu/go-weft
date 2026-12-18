# go-weft

A lightweight Go library for directed multigraphs with immutable snapshots and composable graph views.

Weft separates graph identity, graph representation, and content ownership. Graph algorithms operate on a common read-only interface, regardless of how the graph is represented or composed.

## Features

- Directed multigraphs supporting parallel edges and self-loops.
- Independent node and edge identities.
- Immutable graph snapshots.
- Lazy graph filtering, reversal, subgraph selection, and composition.
- Iterator-based traversal using Go's `iter.Seq`.
- Optional JSON Lines persistence and content-addressed storage.
- No third-party dependencies.

## Installation

Requires Go 1.27.4 or later.

```sh
go get github.com/kamichidu/go-weft
```

## Quick start

```go
package main

import (
	"fmt"

	"github.com/kamichidu/go-weft"
)

func main() {
	g, err := weft.NewGraph(
		[]weft.Node{
			{ID: "a"},
			{ID: "b"},
			{ID: "c"},
		},
		[]weft.Edge{
			{ID: "ab", From: "a", To: "b"},
			{ID: "bc", From: "b", To: "c"},
		},
	)
	if err != nil {
		panic(err)
	}

	for id := range weft.BreadthFirst(g, "a") {
		fmt.Println(id)
	}

	fmt.Println(weft.Reachable(g, "a", "c"))
	fmt.Println(weft.Reachable(weft.Reverse(g), "c", "a"))
}
```

Output:

```text
a
b
c
true
true
```

## Graph model

Nodes and edges have separate identity types:

```go
type NodeID string
type EdgeID string

type Node struct {
	ID         NodeID
	ContentRef *ContentRef
}

type Edge struct {
	ID         EdgeID
	From       NodeID
	To         NodeID
	ContentRef *ContentRef
}
```

Identities are supplied by the caller and are globally scoped within their respective types.

Identity is independent of graph membership and representation. The same identity may appear in different graphs or views with different representations. For example, reversing an edge changes its observable endpoints without changing its identity.

Content references are optional and opaque. The graph itself neither owns nor resolves the referenced content.

## Observations

All graph operations use the `Observation` interface.

```go
type Observation interface {
	NodeIDs() iter.Seq[NodeID]
	EdgeIDs() iter.Seq[EdgeID]

	LookupNode(NodeID) (Node, bool)
	LookupEdge(EdgeID) (Edge, bool)

	Outgoing(NodeID) iter.Seq[EdgeID]
	Incoming(NodeID) iter.Seq[EdgeID]
}
```

An observation exposes a stable set of graph facts for its lifetime. Applications explicitly select the observation on which an operation is performed.

The built-in `Snapshot` implementation is immutable and supports concurrent reads. Applications may also provide their own implementations of `Observation` that satisfy the same contract.

## Views and composition

Views expose different representations or selections of a graph without materializing a new graph.

| Function | Description |
|---|---|
| `Filter` | Select nodes and edges using predicates. |
| `Reverse` | Reverse edge directions while preserving identities. |
| `Subgraph` | Select explicit node and edge identities. |
| `Compose` | Combine multiple observations. |

Views can be nested and passed directly to graph algorithms.

```go
view := weft.Filter(g, func(n weft.Node) bool {
	return n.ID != "c"
}, nil)

reversed := weft.Reverse(view)

fmt.Println(weft.Reachable(reversed, "b", "a"))
```

Composition coalesces equivalent representations of the same identity and rejects conflicting representations. It does not implicitly merge or overwrite graph facts.

```go
combined, err := weft.Compose([]weft.Observation{
	graphA,
	graphB,
})
```

All views preserve endpoint closure: an observed edge always connects two observed nodes.

## Algorithms

The following algorithms operate on any `Observation`:

| Function | Description |
|---|---|
| `BreadthFirst` | Iterator-based breadth-first traversal. |
| `Reachable` | Directed reachability. |
| `InDegree` | Number of incoming edges. |
| `OutDegree` | Number of outgoing edges. |

Parallel edges are counted independently. Enumeration order is unspecified unless otherwise documented.

## Persistence

Persistence is independent of the graph core and provided through separate packages.

| Package | Purpose |
|---|---|
| `weft` | Graph model, observations, views, and algorithms. |
| `weft/codec` | JSON Lines encoding and decoding. |
| `weft/graphfile` | Graph file persistence using atomic replacement. |
| `weft/content` | Directory-backed, content-addressed blob storage. |

### Graph serialization

Graphs use a simple JSON Lines representation:

```jsonl
{"node":{"id":"a","content_ref":null}}
{"node":{"id":"b","content_ref":null}}
{"edge":{"id":"ab","from":"a","to":"b","content_ref":null}}
```

The codec operates on standard `io.Reader` and `io.Writer` interfaces.

Views can be encoded directly. The serialized graph contains the facts exposed by the selected observation, not the view definition.

### Content storage

The optional content store stores immutable blobs addressed by SHA-256 hashes.

```go
store, err := content.NewStore("./objects")
if err != nil {
	panic(err)
}

ref, err := store.Put(strings.NewReader("Hello, Weft"))
if err != nil {
	panic(err)
}

node := weft.Node{
	ID:         "greeting",
	ContentRef: &ref,
}
```

The content store requires an existing, trusted directory and a local filesystem supporting the required atomic publication and directory synchronization operations. Content hashes are not reverified on reads.

Graph persistence and content storage are independent. Applications are responsible for their write ordering and lifecycle management.

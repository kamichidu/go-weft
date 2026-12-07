// Package codec reads and writes the JSON Lines representation of a weft graph.
package codec

import (
	"bufio"
	"bytes"
	"encoding/json/jsontext"
	jsonv2 "encoding/json/v2"
	"errors"
	"fmt"
	"io"

	"github.com/kamichidu/go-weft"
)

type nodeRecord struct {
	ID         string  `json:"id"`
	ContentRef *string `json:"content_ref"`
}

type edgeRecord struct {
	ID         string  `json:"id"`
	From       string  `json:"from"`
	To         string  `json:"to"`
	ContentRef *string `json:"content_ref"`
}

type nodePayload struct {
	ID         *string        `json:"id"`
	ContentRef jsontext.Value `json:"content_ref"`
}

type edgePayload struct {
	ID         *string        `json:"id"`
	From       *string        `json:"from"`
	To         *string        `json:"to"`
	ContentRef jsontext.Value `json:"content_ref"`
}

// Encode writes one JSON object per line, nodes first and edges second.
// It retains only one representation and its encoded record at a time.
func Encode(w io.Writer, g weft.Observation) error {
	for id := range g.NodeIDs() {
		node, _ := g.LookupNode(id)
		record := struct {
			Node nodeRecord `json:"node"`
		}{Node: nodeRecord{ID: string(node.ID), ContentRef: refString(node.ContentRef)}}
		if err := encodeLine(w, record); err != nil {
			return fmt.Errorf("encode node %q: %w", id, err)
		}
	}
	for id := range g.EdgeIDs() {
		edge, _ := g.LookupEdge(id)
		record := struct {
			Edge edgeRecord `json:"edge"`
		}{Edge: edgeRecord{ID: string(edge.ID), From: string(edge.From), To: string(edge.To), ContentRef: refString(edge.ContentRef)}}
		if err := encodeLine(w, record); err != nil {
			return fmt.Errorf("encode edge %q: %w", id, err)
		}
	}
	return nil
}

func encodeLine(w io.Writer, record any) error {
	b, err := jsonv2.Marshal(record)
	if err != nil {
		return err
	}
	n, err := w.Write(b)
	if err != nil {
		return err
	}
	if n != len(b) {
		return io.ErrShortWrite
	}
	n, err = io.WriteString(w, "\n")
	if err != nil {
		return err
	}
	if n != 1 {
		return io.ErrShortWrite
	}
	return nil
}

func refString(ref *weft.ContentRef) *string {
	if ref == nil {
		return nil
	}
	s := string(*ref)
	return &s
}

// Decode reads strict JSON Lines records and constructs a snapshot through NewGraph.
func Decode(r io.Reader) (weft.Snapshot, error) {
	reader := bufio.NewReader(r)
	var nodes []weft.Node
	var edges []weft.Edge
	line := 0
	for {
		lineBytes, readErr := reader.ReadBytes('\n')
		if len(lineBytes) == 0 && readErr == io.EOF {
			break
		}
		if readErr != nil && readErr != io.EOF {
			return weft.Snapshot{}, fmt.Errorf("read record: %w", readErr)
		}
		line++
		b := lineBytes
		if len(b) > 0 && b[len(b)-1] == '\n' {
			b = b[:len(b)-1]
		}
		if len(b) > 0 && b[len(b)-1] == '\r' {
			b = b[:len(b)-1]
		}
		if len(bytes.TrimSpace(b)) == 0 {
			return weft.Snapshot{}, fmt.Errorf("record %d: blank lines are not allowed", line)
		}
		var root map[string]jsontext.Value
		if err := jsonv2.Unmarshal(b, &root); err != nil {
			return weft.Snapshot{}, fmt.Errorf("record %d: %w", line, err)
		}
		if len(root) != 1 {
			return weft.Snapshot{}, fmt.Errorf("record %d: expected exactly one root key", line)
		}
		for key, payload := range root {
			switch key {
			case "node":
				node, err := parseNode(payload)
				if err != nil {
					return weft.Snapshot{}, fmt.Errorf("record %d node: %w", line, err)
				}
				nodes = append(nodes, node)
			case "edge":
				edge, err := parseEdge(payload)
				if err != nil {
					return weft.Snapshot{}, fmt.Errorf("record %d edge: %w", line, err)
				}
				edges = append(edges, edge)
			default:
				return weft.Snapshot{}, fmt.Errorf("record %d: unknown root key %q", line, key)
			}
		}
	}
	g, err := weft.NewGraph(nodes, edges)
	if err != nil {
		return weft.Snapshot{}, fmt.Errorf("construct graph: %w", err)
	}
	return g, nil
}

func parseNode(raw jsontext.Value) (weft.Node, error) {
	if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return weft.Node{}, errors.New("null payload")
	}
	var payload nodePayload
	if err := jsonv2.Unmarshal(raw, &payload, jsonv2.RejectUnknownMembers(true)); err != nil {
		return weft.Node{}, fmt.Errorf("invalid node fields: %w", err)
	}
	if payload.ID == nil {
		return weft.Node{}, errors.New("missing or null field \"id\"")
	}
	if len(payload.ContentRef) == 0 {
		return weft.Node{}, errors.New("missing field \"content_ref\"")
	}
	ref, err := refField(payload.ContentRef)
	return weft.Node{ID: weft.NodeID(*payload.ID), ContentRef: ref}, err
}

func parseEdge(raw jsontext.Value) (weft.Edge, error) {
	if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return weft.Edge{}, errors.New("null payload")
	}
	var payload edgePayload
	if err := jsonv2.Unmarshal(raw, &payload, jsonv2.RejectUnknownMembers(true)); err != nil {
		return weft.Edge{}, fmt.Errorf("invalid edge fields: %w", err)
	}
	if payload.ID == nil || payload.From == nil || payload.To == nil {
		return weft.Edge{}, errors.New("missing or null required edge field")
	}
	if len(payload.ContentRef) == 0 {
		return weft.Edge{}, errors.New("missing field \"content_ref\"")
	}
	ref, err := refField(payload.ContentRef)
	return weft.Edge{ID: weft.EdgeID(*payload.ID), From: weft.NodeID(*payload.From), To: weft.NodeID(*payload.To), ContentRef: ref}, err
}

func refField(raw jsontext.Value) (*weft.ContentRef, error) {
	if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return nil, nil
	}
	var value string
	if err := jsonv2.Unmarshal(raw, &value); err != nil {
		return nil, errors.New("field \"content_ref\" must be a string or null")
	}
	ref := weft.ContentRef(value)
	return &ref, nil
}

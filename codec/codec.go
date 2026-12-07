// Package codec reads and writes the JSON Lines representation of a weft graph.
package codec

import (
	"bufio"
	"bytes"
	"encoding/json"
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

// Encode writes one JSON object per line, nodes first and edges second.
// Each record is written as soon as its representation is looked up.
func Encode(w io.Writer, g weft.Observation) error {
	enc := json.NewEncoder(w)
	for id := range g.NodeIDs() {
		node, ok := g.LookupNode(id)
		if !ok {
			return fmt.Errorf("node %q disappeared during encoding", id)
		}
		record := struct {
			Node nodeRecord `json:"node"`
		}{Node: nodeRecord{ID: string(node.ID), ContentRef: refString(node.ContentRef)}}
		if err := enc.Encode(record); err != nil {
			return fmt.Errorf("encode node %q: %w", id, err)
		}
	}
	for id := range g.EdgeIDs() {
		edge, ok := g.LookupEdge(id)
		if !ok {
			return fmt.Errorf("edge %q disappeared during encoding", id)
		}
		record := struct {
			Edge edgeRecord `json:"edge"`
		}{Edge: edgeRecord{ID: string(edge.ID), From: string(edge.From), To: string(edge.To), ContentRef: refString(edge.ContentRef)}}
		if err := enc.Encode(record); err != nil {
			return fmt.Errorf("encode edge %q: %w", id, err)
		}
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
	s := bufio.NewReader(r)
	var nodes []weft.Node
	var edges []weft.Edge
	line := 0
	for {
		lineBytes, readErr := s.ReadBytes('\n')
		if len(lineBytes) == 0 && readErr == io.EOF {
			break
		}
		if readErr != nil && readErr != io.EOF {
			return weft.Snapshot{}, fmt.Errorf("read record: %w", readErr)
		}
		line++
		// A physical line is one JSON Lines record. Permit the CR byte in
		// CRLF, but do not trim other whitespace that could hide a multiline
		// record boundary.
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
		if err := rejectDuplicateObjectKeys(b); err != nil {
			return weft.Snapshot{}, fmt.Errorf("record %d: %w", line, err)
		}
		var raw map[string]json.RawMessage
		if err := json.Unmarshal(b, &raw); err != nil {
			return weft.Snapshot{}, fmt.Errorf("record %d: %w", line, err)
		}
		if raw == nil {
			return weft.Snapshot{}, fmt.Errorf("record %d: record must be an object", line)
		}
		if len(raw) != 1 {
			return weft.Snapshot{}, fmt.Errorf("record %d: expected exactly one root key", line)
		}
		if payload, ok := raw["node"]; ok {
			node, err := parseNode(payload)
			if err != nil {
				return weft.Snapshot{}, fmt.Errorf("record %d node: %w", line, err)
			}
			nodes = append(nodes, node)
			continue
		}
		if payload, ok := raw["edge"]; ok {
			edge, err := parseEdge(payload)
			if err != nil {
				return weft.Snapshot{}, fmt.Errorf("record %d edge: %w", line, err)
			}
			edges = append(edges, edge)
			continue
		}
		return weft.Snapshot{}, fmt.Errorf("record %d: unknown root key", line)
	}
	g, err := weft.NewGraph(nodes, edges)
	if err != nil {
		return weft.Snapshot{}, fmt.Errorf("construct graph: %w", err)
	}
	return g, nil
}

// rejectDuplicateObjectKeys validates object member uniqueness without building
// a second representation of the record. JSON decoders otherwise silently keep
// only the last value for a repeated key.
func rejectDuplicateObjectKeys(b []byte) error {
	d := json.NewDecoder(bytes.NewReader(b))
	var value func() error
	value = func() error {
		tok, err := d.Token()
		if err != nil {
			return err
		}
		delim, ok := tok.(json.Delim)
		if !ok {
			return nil
		}
		switch delim {
		case '{':
			seen := make(map[string]struct{})
			for d.More() {
				keyToken, err := d.Token()
				if err != nil {
					return err
				}
				key, ok := keyToken.(string)
				if !ok {
					return errors.New("object key is not a string")
				}
				if _, exists := seen[key]; exists {
					return fmt.Errorf("duplicate object key %q", key)
				}
				seen[key] = struct{}{}
				if err := value(); err != nil {
					return err
				}
			}
			_, err = d.Token()
			return err
		case '[':
			for d.More() {
				if err := value(); err != nil {
					return err
				}
			}
			_, err = d.Token()
			return err
		default:
			return errors.New("unexpected JSON delimiter")
		}
	}
	if err := value(); err != nil {
		return fmt.Errorf("invalid JSON record: %w", err)
	}
	if _, err := d.Token(); err != io.EOF {
		if err == nil {
			return errors.New("multiple JSON values in record")
		}
		return fmt.Errorf("invalid JSON record boundary: %w", err)
	}
	return nil
}

func parseNode(raw json.RawMessage) (weft.Node, error) {
	if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return weft.Node{}, errors.New("null payload")
	}
	fields, err := parseFields(raw, "id", "content_ref")
	if err != nil {
		return weft.Node{}, err
	}
	id, err := stringField(fields, "id", true)
	if err != nil {
		return weft.Node{}, err
	}
	ref, err := refField(fields)
	return weft.Node{ID: weft.NodeID(id), ContentRef: ref}, err
}

func parseEdge(raw json.RawMessage) (weft.Edge, error) {
	if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return weft.Edge{}, errors.New("null payload")
	}
	fields, err := parseFields(raw, "id", "from", "to", "content_ref")
	if err != nil {
		return weft.Edge{}, err
	}
	id, err := stringField(fields, "id", true)
	if err != nil {
		return weft.Edge{}, err
	}
	from, err := stringField(fields, "from", true)
	if err != nil {
		return weft.Edge{}, err
	}
	to, err := stringField(fields, "to", true)
	if err != nil {
		return weft.Edge{}, err
	}
	ref, err := refField(fields)
	return weft.Edge{ID: weft.EdgeID(id), From: weft.NodeID(from), To: weft.NodeID(to), ContentRef: ref}, err
}

func parseFields(raw json.RawMessage, allowed ...string) (map[string]json.RawMessage, error) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return nil, errors.New("payload must be an object")
	}
	if fields == nil {
		return nil, errors.New("payload must be an object")
	}
	allowedSet := make(map[string]bool, len(allowed))
	for _, name := range allowed {
		allowedSet[name] = true
	}
	for name := range fields {
		if !allowedSet[name] {
			return nil, fmt.Errorf("unknown field %q", name)
		}
	}
	for _, name := range allowed {
		if _, ok := fields[name]; !ok {
			return nil, fmt.Errorf("missing field %q", name)
		}
	}
	return fields, nil
}

func stringField(fields map[string]json.RawMessage, name string, required bool) (string, error) {
	b := bytes.TrimSpace(fields[name])
	if bytes.Equal(b, []byte("null")) {
		if required {
			return "", fmt.Errorf("field %q must be a string", name)
		}
		return "", nil
	}
	var value string
	if err := json.Unmarshal(b, &value); err != nil {
		return "", fmt.Errorf("field %q must be a string", name)
	}
	return value, nil
}

func refField(fields map[string]json.RawMessage) (*weft.ContentRef, error) {
	b := bytes.TrimSpace(fields["content_ref"])
	if bytes.Equal(b, []byte("null")) {
		return nil, nil
	}
	var value string
	if err := json.Unmarshal(b, &value); err != nil {
		return nil, errors.New("field \"content_ref\" must be a string or null")
	}
	ref := weft.ContentRef(value)
	return &ref, nil
}

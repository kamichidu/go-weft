package codec

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"iter"
	"strings"
	"testing"

	"github.com/kamichidu/go-weft"
)

func TestRoundTripAndEmpty(t *testing.T) {
	empty, err := Decode(strings.NewReader(""))
	if err != nil || countNodes(empty) != 0 || countEdges(empty) != 0 {
		t.Fatalf("empty decode: graph=%v err=%v", empty, err)
	}
	emptyRef := weft.ContentRef("")
	edgeRef := weft.ContentRef("opaque-edge-ref")
	g, err := weft.NewGraph(
		[]weft.Node{{ID: "a"}, {ID: "b", ContentRef: &emptyRef}},
		[]weft.Edge{{ID: "e1", From: "a", To: "b", ContentRef: &edgeRef}, {ID: "e2", From: "a", To: "b"}, {ID: "loop", From: "b", To: "b"}},
	)
	if err != nil {
		t.Fatal(err)
	}
	var encoded bytes.Buffer
	if err := Encode(&encoded, g); err != nil {
		t.Fatal(err)
	}
	decoded, err := Decode(&encoded)
	if err != nil {
		t.Fatal(err)
	}
	if countNodes(decoded) != 2 || countEdges(decoded) != 3 {
		t.Fatal("round trip lost graph elements")
	}
	if n, ok := decoded.LookupNode("a"); !ok || n.ContentRef != nil {
		t.Fatal("nil ref changed")
	}
	if n, ok := decoded.LookupNode("b"); !ok || n.ContentRef == nil || *n.ContentRef != "" {
		t.Fatal("present empty ref changed")
	}
	if e, ok := decoded.LookupEdge("e1"); !ok || e.From != "a" || e.To != "b" || e.ContentRef == nil || *e.ContentRef != edgeRef {
		t.Fatalf("edge representation changed: %#v", e)
	}
}

func TestDecodeOrderAndMalformedRecords(t *testing.T) {
	valid := `{"edge":{"id":"e","from":"a","to":"b","content_ref":null}}` + "\n" + `{"node":{"id":"a","content_ref":null}}` + "\n" + `{"node":{"id":"b","content_ref":null}}`
	if _, err := Decode(strings.NewReader(valid)); err != nil {
		t.Fatalf("edge-first: %v", err)
	}
	bad := []string{
		`null`, `[]`, `{}`, `{"node":null}`, `{"node":{"id":"x","content_ref":null},"edge":{}}`,
		`{"wat":{}}`, `{"node":{"id":"x"}}`, `{"node":{"id":1,"content_ref":null}}`,
		`{"node":{"id":"x","content_ref":false}}`, `{"node":{"id":"x","content_ref":null,"extra":1}}`,
		`{"node":{"id":"x","id":"y","content_ref":null}}`, `{"node":{},"node":{}}`,
		`{"node":{"id":"x","content_ref":null}} {"node":{"id":"y","content_ref":null}}`,
		"\n" + `{"node":{"id":"x","content_ref":null}}`,
		"{\n  \"node\": {\"id\": \"x\", \"content_ref\": null}\n}",
		"   \n" + `{"node":{"id":"x","content_ref":null}}`,
		`{"node":{"id":"\ud800","content_ref":null}}`,
		`{"node":{"id":"\udc00","content_ref":null}}`,
	}
	for _, input := range bad {
		t.Run(input, func(t *testing.T) {
			if _, err := Decode(strings.NewReader(input)); err == nil {
				t.Fatalf("accepted malformed %q", input)
			}
		})
	}
	invalidUTF8 := append([]byte(`{"node":{"id":"`), 0xff)
	invalidUTF8 = append(invalidUTF8, []byte(`","content_ref":null}}`)...)
	if _, err := Decode(bytes.NewReader(invalidUTF8)); err == nil {
		t.Fatal("accepted invalid UTF-8")
	}
	for _, input := range []string{
		`{"node":{"id":"x","content_ref":null}}` + "\n" + `{"node":{"id":"x","content_ref":null}}`,
		`{"edge":{"id":"e","from":"missing","to":"missing","content_ref":null}}`,
	} {
		if _, err := Decode(strings.NewReader(input)); err == nil {
			t.Fatalf("accepted invalid graph %q", input)
		}
	}
}

type failWriter struct{}

func (failWriter) Write([]byte) (int, error) { return 0, errors.New("write failed") }

type shortWriter struct{}

func (shortWriter) Write(p []byte) (int, error) { return len(p) - 1, nil }

func TestEncodeStreamsAndPropagatesWriterFailure(t *testing.T) {
	g, _ := weft.NewGraph([]weft.Node{{ID: "a"}}, nil)
	if err := Encode(failWriter{}, g); err == nil {
		t.Fatal("expected writer error")
	}
	if err := Encode(shortWriter{}, g); !errors.Is(err, io.ErrShortWrite) {
		t.Fatalf("short write error = %v, want %v", err, io.ErrShortWrite)
	}
	if err := Encode(io.Discard, g); err != nil {
		t.Fatal(err)
	}
	yielded := 0
	stream := streamingObservation{yielded: &yielded}
	if err := Encode(failWriter{}, stream); err == nil {
		t.Fatal("expected streaming writer error")
	}
	if yielded != 1 {
		t.Fatalf("Encode enumerated %d nodes before first write; want 1", yielded)
	}
}

func TestEncodeRejectsInvalidUTF8WithoutChangingGraphIdentity(t *testing.T) {
	invalidID := weft.NodeID(string([]byte{0xff}))
	g, err := weft.NewGraph([]weft.Node{{ID: invalidID}}, nil)
	if err != nil {
		t.Fatalf("graph core unexpectedly rejected the identity: %v", err)
	}
	if err := Encode(io.Discard, g); err == nil {
		t.Fatal("Encode accepted invalid UTF-8")
	}
}

type streamingObservation struct{ yielded *int }

func (g streamingObservation) NodeIDs() iter.Seq[weft.NodeID] {
	return func(yield func(weft.NodeID) bool) {
		for i := range 1000 {
			*g.yielded++
			if !yield(weft.NodeID(fmt.Sprintf("n%d", i))) {
				return
			}
		}
	}
}
func (streamingObservation) EdgeIDs() iter.Seq[weft.EdgeID] { return func(func(weft.EdgeID) bool) {} }
func (streamingObservation) LookupNode(id weft.NodeID) (weft.Node, bool) {
	return weft.Node{ID: id}, true
}
func (streamingObservation) LookupEdge(weft.EdgeID) (weft.Edge, bool) { return weft.Edge{}, false }
func (streamingObservation) Outgoing(weft.NodeID) iter.Seq[weft.EdgeID] {
	return func(func(weft.EdgeID) bool) {}
}
func (streamingObservation) Incoming(weft.NodeID) iter.Seq[weft.EdgeID] {
	return func(func(weft.EdgeID) bool) {}
}

func TestRoundTripViewRepresentation(t *testing.T) {
	g, err := weft.NewGraph([]weft.Node{{ID: "a"}, {ID: "b"}}, []weft.Edge{{ID: "e", From: "a", To: "b"}})
	if err != nil {
		t.Fatal(err)
	}
	view := weft.Reverse(g)
	var encoded bytes.Buffer
	if err := Encode(&encoded, view); err != nil {
		t.Fatal(err)
	}
	decoded, err := Decode(&encoded)
	if err != nil {
		t.Fatal(err)
	}
	e, ok := decoded.LookupEdge("e")
	if !ok || e.From != "b" || e.To != "a" {
		t.Fatalf("view representation lost: %#v", e)
	}
}

func countNodes(g weft.Observation) (n int) {
	for range g.NodeIDs() {
		n++
	}
	return
}
func countEdges(g weft.Observation) (n int) {
	for range g.EdgeIDs() {
		n++
	}
	return
}

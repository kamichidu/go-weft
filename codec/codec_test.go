package codec

import (
	"bytes"
	"errors"
	"io"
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
	g, err := weft.NewGraph(
		[]weft.Node{{ID: "a"}, {ID: "b", ContentRef: &emptyRef}},
		[]weft.Edge{{ID: "e1", From: "a", To: "b"}, {ID: "e2", From: "a", To: "b"}, {ID: "loop", From: "b", To: "b"}},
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
	}
	for _, input := range bad {
		t.Run(input, func(t *testing.T) {
			if _, err := Decode(strings.NewReader(input)); err == nil {
				t.Fatalf("accepted malformed %q", input)
			}
		})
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

func TestEncodeStreamsAndPropagatesWriterFailure(t *testing.T) {
	g, _ := weft.NewGraph([]weft.Node{{ID: "a"}}, nil)
	if err := Encode(failWriter{}, g); err == nil {
		t.Fatal("expected writer error")
	}
	if err := Encode(io.Discard, g); err != nil {
		t.Fatal(err)
	}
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

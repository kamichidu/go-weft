package content

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/kamichidu/go-weft"
)

func TestPutOpenAndDeduplicateConcurrent(t *testing.T) {
	s, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	const content = "same immutable content"
	const writers = 12
	refs := make([]weft.ContentRef, writers)
	errs := make([]error, writers)
	var wg sync.WaitGroup
	for i := range writers {
		wg.Add(1)
		go func(i int) { defer wg.Done(); refs[i], errs[i] = s.Put(strings.NewReader(content)) }(i)
	}
	wg.Wait()
	for i := range refs {
		if errs[i] != nil {
			t.Fatal(errs[i])
		}
		if refs[i] != refs[0] {
			t.Fatalf("different refs: %q vs %q", refs[i], refs[0])
		}
	}
	entries, err := os.ReadDir(s.dir + "/sha256")
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if strings.Contains(entry.Name(), "tmp") {
			t.Fatalf("temporary object remains after successful puts: %s", entry.Name())
		}
	}
	r, err := s.Open(refs[0])
	if err != nil {
		t.Fatal(err)
	}
	got, err := io.ReadAll(r)
	if closeErr := r.Close(); err == nil {
		err = closeErr
	}
	if err != nil || !bytes.Equal(got, []byte(content)) {
		t.Fatalf("read %q: %v", got, err)
	}
}

func TestOpenRejectsInvalidReferences(t *testing.T) {
	s, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, ref := range []weft.ContentRef{"", "sha256:", weft.ContentRef("SHA256:" + strings.Repeat("a", 64)), weft.ContentRef("sha256:" + strings.Repeat("A", 64)), weft.ContentRef("sha256:" + strings.Repeat("a", 63)), weft.ContentRef("sha256:" + strings.Repeat("a", 64) + "/../x")} {
		if _, err := s.Open(ref); err == nil {
			t.Fatalf("accepted %q", ref)
		}
	}
}

func TestNewStoreRequiresExistingDirectory(t *testing.T) {
	root := t.TempDir() + "/not-created"
	if _, err := NewStore(root); err == nil {
		t.Fatal("NewStore created a missing store root")
	}
	if _, err := os.Stat(root); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing root changed: %v", err)
	}
}

func TestPutDoesNotReplaceExistingAddress(t *testing.T) {
	root := t.TempDir()
	s, err := NewStore(root)
	if err != nil {
		t.Fatal(err)
	}
	const content = "expected content"
	ref := weft.ContentRef("sha256:" + fmt.Sprintf("%x", sha256.Sum256([]byte(content))))
	shard := filepath.Join(root, "sha256", string(ref)[len("sha256:"):][:2])
	if err := os.MkdirAll(shard, 0o755); err != nil {
		t.Fatal(err)
	}
	object := filepath.Join(shard, string(ref)[len("sha256:")+2:])
	if err := os.WriteFile(object, []byte("existing object"), 0o600); err != nil {
		t.Fatal(err)
	}
	gotRef, err := s.Put(strings.NewReader(content))
	if err != nil || gotRef != ref {
		t.Fatalf("Put: ref=%q err=%v", gotRef, err)
	}
	got, err := os.ReadFile(object)
	if err != nil || string(got) != "existing object" {
		t.Fatalf("existing address replaced: %q %v", got, err)
	}
	entries, err := os.ReadDir(filepath.Join(root, "sha256"))
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if strings.Contains(entry.Name(), "tmp") {
			t.Fatalf("temporary file remains: %s", entry.Name())
		}
	}
}

type failingReader struct{}

func (failingReader) Read([]byte) (int, error) { return 0, errors.New("read failure") }

func TestPutReaderFailureCleansTemporary(t *testing.T) {
	dir := t.TempDir()
	s, err := NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Put(failingReader{}); err == nil {
		t.Fatal("expected reader failure")
	}
	entries, err := os.ReadDir(dir + "/sha256")
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if strings.Contains(entry.Name(), "tmp") {
			t.Fatalf("temporary file remains: %s", entry.Name())
		}
	}
}

func TestReferenceAddress(t *testing.T) {
	s, _ := NewStore(t.TempDir())
	ref, err := s.Put(strings.NewReader(""))
	if err != nil {
		t.Fatal(err)
	}
	if ref != weft.ContentRef(fmt.Sprintf("sha256:%x", sha256Empty)) {
		t.Fatalf("unexpected empty hash %q", ref)
	}
}

var sha256Empty = [32]byte{0xe3, 0xb0, 0xc4, 0x42, 0x98, 0xfc, 0x1c, 0x14, 0x9a, 0xfb, 0xf4, 0xc8, 0x99, 0x6f, 0xb9, 0x24, 0x27, 0xae, 0x41, 0xe4, 0x64, 0x9b, 0x93, 0x4c, 0xa4, 0x95, 0x99, 0x1b, 0x78, 0x52, 0xb8, 0x55}

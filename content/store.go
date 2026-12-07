// Package content implements a directory-backed immutable content store.
package content

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/kamichidu/go-weft"
)

// Store keeps immutable blobs under dir. The directory is trusted and must not
// be externally mutated; Open does not verify hashes.
type Store struct {
	dir string
}

// NewStore creates a store rooted at dir.
func NewStore(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("create store directory: %w", err)
	}
	return &Store{dir: dir}, nil
}

// Put streams r into a temporary file, hashes it, and publishes its immutable object.
func (s *Store) Put(r io.Reader) (weft.ContentRef, error) {
	root := filepath.Join(s.dir, "sha256")
	if err := os.MkdirAll(root, 0o755); err != nil {
		return "", fmt.Errorf("create object directory: %w", err)
	}
	tmp, err := os.CreateTemp(root, ".object-tmp-*")
	if err != nil {
		return "", fmt.Errorf("create temporary object: %w", err)
	}
	name := tmp.Name()
	remove := true
	defer func() {
		if remove {
			_ = os.Remove(name)
		}
	}()
	h := sha256.New()
	if _, err := io.Copy(io.MultiWriter(tmp, h), r); err != nil {
		_ = tmp.Close()
		return "", fmt.Errorf("write object: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return "", fmt.Errorf("sync temporary object: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return "", fmt.Errorf("close temporary object: %w", err)
	}
	hexsum := hex.EncodeToString(h.Sum(nil))
	ref := weft.ContentRef("sha256:" + hexsum)
	dir := filepath.Join(root, hexsum[:2])
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("create object shard: %w", err)
	}
	destination := filepath.Join(dir, hexsum[2:])
	published := false
	if err := publishNoReplace(name, destination); err != nil {
		if errors.Is(err, os.ErrExist) {
			// Another publisher may have won. Sync the containing directories
			// before reporting success for the shared immutable object.
		} else {
			return "", fmt.Errorf("publish object: %w", err)
		}
	} else {
		published = true
		// The destination is now a separate hard link to the completed inode;
		// remove the temporary name on every path, including durability errors.
		if err := os.Remove(name); err != nil {
			return ref, fmt.Errorf("object published but temporary file cleanup failed: %w", err)
		}
		remove = false
	}
	if err := syncDirectory(dir); err != nil {
		if published {
			return ref, fmt.Errorf("object published but durability uncertain: %w", err)
		}
		return "", fmt.Errorf("sync object directory: %w", err)
	}
	if err := syncDirectory(root); err != nil {
		if published {
			return ref, fmt.Errorf("object published but durability uncertain: %w", err)
		}
		return "", fmt.Errorf("sync object root: %w", err)
	}
	if err := syncDirectory(s.dir); err != nil {
		if published {
			return ref, fmt.Errorf("object published but durability uncertain: %w", err)
		}
		return "", fmt.Errorf("sync store directory: %w", err)
	}
	return ref, nil
}

// Open opens a content object after strictly validating its reference.
func (s *Store) Open(ref weft.ContentRef) (io.ReadCloser, error) {
	dir, base, err := objectParts(string(ref))
	if err != nil {
		return nil, err
	}
	return os.Open(filepath.Join(s.dir, "sha256", dir, base))
}

func objectParts(ref string) (string, string, error) {
	const prefix = "sha256:"
	if !strings.HasPrefix(ref, prefix) || len(ref) != len(prefix)+sha256.Size*2 {
		return "", "", errors.New("invalid content reference")
	}
	value := strings.TrimPrefix(ref, prefix)
	for _, c := range value {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return "", "", errors.New("invalid content reference")
		}
	}
	if _, err := hex.DecodeString(value); err != nil {
		return "", "", errors.New("invalid content reference")
	}
	return value[:2], value[2:], nil
}

// publishNoReplace uses a hard link as an atomic no-replace publication on the
// supported local filesystems. Both paths reside on the same filesystem.
func publishNoReplace(tmp, destination string) error {
	return os.Link(tmp, destination)
}

func syncDirectory(path string) error {
	d, err := os.Open(path)
	if err != nil {
		return err
	}
	return errors.Join(d.Sync(), d.Close())
}

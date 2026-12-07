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

// NewStore opens a store in an existing directory. The caller owns the root
// directory and its durability; NewStore does not create it.
func NewStore(dir string) (*Store, error) {
	info, err := os.Stat(dir)
	if err != nil {
		return nil, fmt.Errorf("stat store directory: %w", err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("store root %q is not a directory", dir)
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
	var cleanupErr error
	// A same-filesystem hard link publishes atomically without replacing an
	// existing destination on the supported local filesystems.
	if err := os.Link(name, destination); err != nil {
		if errors.Is(err, os.ErrExist) {
			// Another publisher may have won; the same directory sync below
			// makes the shared publication durable before returning success.
		} else {
			return "", fmt.Errorf("publish object: %w", err)
		}
	} else {
		published = true
	}
	// The destination, when newly linked, is a separate name for the completed
	// inode. Remove the temporary name before syncing the affected directories.
	if err := os.Remove(name); err != nil {
		cleanupErr = fmt.Errorf("remove temporary object: %w", err)
	} else {
		remove = false
	}
	var postErr error
	if cleanupErr != nil {
		postErr = cleanupErr
	}
	if err := syncDirectory(dir); err != nil {
		postErr = errors.Join(postErr, fmt.Errorf("sync object directory: %w", err))
	}
	if err := syncDirectory(root); err != nil {
		postErr = errors.Join(postErr, fmt.Errorf("sync object root: %w", err))
	}
	// The caller supplied s.dir as the durability boundary. Sync it to persist
	// the sha256 child if this Put created that directory; never sync its parent.
	if err := syncDirectory(s.dir); err != nil {
		postErr = errors.Join(postErr, fmt.Errorf("sync store root: %w", err))
	}
	if postErr != nil {
		if published {
			return ref, fmt.Errorf("object published; durability or cleanup uncertain: %w", postErr)
		}
		return ref, fmt.Errorf("existing object durability or cleanup uncertain: %w", postErr)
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
	return value[:2], value[2:], nil
}

func syncDirectory(path string) error {
	d, err := os.Open(path)
	if err != nil {
		return err
	}
	return errors.Join(d.Sync(), d.Close())
}

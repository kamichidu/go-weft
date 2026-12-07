// Package graphfile provides file helpers for persisted weft observations.
package graphfile

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/kamichidu/go-weft"
	"github.com/kamichidu/go-weft/codec"
)

// ErrDurabilityUncertain means Save renamed the new graph into place but could
// not sync the containing directory. The new file is published, but persistence
// across a crash is uncertain.
var ErrDurabilityUncertain = errors.New("graph file published but durability is uncertain")

// Save atomically replaces path with the encoded graph. It assumes a local
// filesystem with same-directory atomic rename and directory sync support.
func Save(path string, g weft.Observation) (err error) {
	dir := filepath.Dir(path)
	base := filepath.Base(path)
	tmp, err := os.CreateTemp(dir, "."+base+"-tmp-*")
	if err != nil {
		return fmt.Errorf("create temporary graph file: %w", err)
	}
	tmpName := tmp.Name()
	closed := false
	defer func() {
		if !closed {
			if closeErr := tmp.Close(); err == nil && closeErr != nil {
				err = fmt.Errorf("close temporary graph file: %w", closeErr)
			}
		}
		if err != nil {
			_ = os.Remove(tmpName)
		}
	}()
	if err = codec.Encode(tmp, g); err != nil {
		return fmt.Errorf("encode graph: %w", err)
	}
	if err = tmp.Sync(); err != nil {
		return fmt.Errorf("sync temporary graph file: %w", err)
	}
	if err = tmp.Close(); err != nil {
		closed = true
		return fmt.Errorf("close temporary graph file: %w", err)
	}
	closed = true
	if err = os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("publish graph file: %w", err)
	}
	d, openErr := os.Open(dir)
	if openErr != nil {
		return fmt.Errorf("%w: open containing directory: %v", ErrDurabilityUncertain, openErr)
	}
	syncErr := d.Sync()
	closeErr := d.Close()
	if syncErr != nil || closeErr != nil {
		return fmt.Errorf("%w: sync containing directory: %v", ErrDurabilityUncertain, errors.Join(syncErr, closeErr))
	}
	return nil
}

// Load decodes the graph stored at path.
func Load(path string) (weft.Snapshot, error) {
	f, err := os.Open(path)
	if err != nil {
		return weft.Snapshot{}, err
	}
	g, decodeErr := codec.Decode(f)
	closeErr := f.Close()
	if decodeErr != nil || closeErr != nil {
		return weft.Snapshot{}, errors.Join(decodeErr, closeErr)
	}
	return g, nil
}

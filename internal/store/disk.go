package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/RafaSG13/flare/internal/model"
)

// Disk is a Store that keeps each run as a JSON file named <id>.json under
// <root>/.flare/runs.
type Disk struct {
	dir string
}

var _ Store = (*Disk)(nil)

// NewDisk returns a Disk store rooted at root (typically "."). Nothing is
// created on disk until the first Save.
func NewDisk(root string) *Disk {
	return &Disk{dir: filepath.Join(root, ".flare", "runs")}
}

const ext = ".json"

// Save writes run as indented JSON and returns its ID. The ID's timestamp is
// run.Meta.Date, or the current time if the run has none.
func (d *Disk) Save(run model.Run) (string, error) {
	data, err := json.MarshalIndent(run, "", "  ")
	if err != nil {
		return "", fmt.Errorf("store: serializar run: %w", err)
	}

	when := run.Meta.Date
	if when.IsZero() {
		when = time.Now()
	}
	id := newID(when, data)

	if err := os.MkdirAll(d.dir, 0o755); err != nil {
		return "", fmt.Errorf("store: crear directorio: %w", err)
	}
	if err := os.WriteFile(filepath.Join(d.dir, id+ext), data, 0o644); err != nil {
		return "", fmt.Errorf("store: escribir run: %w", err)
	}
	return id, nil
}

// List returns the IDs of the stored runs in ascending order. A store whose
// directory does not exist yet is empty, not an error.
func (d *Disk) List() ([]string, error) {
	entries, err := os.ReadDir(d.dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("store: listar runs: %w", err)
	}

	var ids []string
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ext) {
			continue
		}
		ids = append(ids, strings.TrimSuffix(name, ext))
	}
	sort.Strings(ids)
	return ids, nil
}

// Get reads the run stored under id. It returns an error wrapping
// ErrNotFound if there is no such run, and rejects IDs that are not plain
// file names (so "../x" cannot escape the store directory).
func (d *Disk) Get(id string) (model.Run, error) {
	if id == "." || !filepath.IsLocal(id) || filepath.Base(id) != id {
		return model.Run{}, fmt.Errorf("store: id inválido %q", id)
	}

	data, err := os.ReadFile(filepath.Join(d.dir, id+ext))
	if errors.Is(err, fs.ErrNotExist) {
		return model.Run{}, fmt.Errorf("%w: %s", ErrNotFound, id)
	}
	if err != nil {
		return model.Run{}, fmt.Errorf("store: leer run %s: %w", id, err)
	}

	var run model.Run
	if err := json.Unmarshal(data, &run); err != nil {
		return model.Run{}, fmt.Errorf("store: run %s corrupto: %w", id, err)
	}
	return run, nil
}

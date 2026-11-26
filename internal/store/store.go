package store

import (
	"errors"

	"github.com/RafaSG13/flare/internal/model"
)

// ErrNotFound is returned (wrapped) by Get when no run has the requested ID.
// Test for it with errors.Is.
var ErrNotFound = errors.New("store: run no encontrado")

// Store persists model.Run values and retrieves them later.
//
// The interface exists so that code that needs history (the CLI, the TUI)
// does not depend on where it lives: tests can use an in-memory fake and the
// disk implementation can be replaced without touching its callers.
type Store interface {
	// Save persists run and returns the ID that identifies it from then on.
	Save(run model.Run) (id string, err error)

	// List returns the IDs of every stored run in ascending order. IDs are
	// chronological, so the last one is the most recent. An empty store
	// yields an empty list and no error.
	List() ([]string, error)

	// Get returns the run stored under id. If there is none, the returned
	// error satisfies errors.Is(err, ErrNotFound).
	Get(id string) (model.Run, error)
}

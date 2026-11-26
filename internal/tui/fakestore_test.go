package tui

import (
	"fmt"

	"github.com/RafaSG13/flare/internal/model"
	"github.com/RafaSG13/flare/internal/store"
)

// fakeStore is an in-memory store.Store for tests.
type fakeStore struct {
	ids  []string
	runs map[string]model.Run
}

var _ store.Store = (*fakeStore)(nil)

// newFakeStore returns a store holding runs in the given order of ids.
func newFakeStore(ids []string, runs map[string]model.Run) *fakeStore {
	return &fakeStore{ids: ids, runs: runs}
}

func (f *fakeStore) Save(run model.Run) (string, error) {
	id := fmt.Sprintf("run-%d", len(f.ids))
	f.ids = append(f.ids, id)
	f.runs[id] = run
	return id, nil
}

func (f *fakeStore) List() ([]string, error) { return f.ids, nil }

func (f *fakeStore) Get(id string) (model.Run, error) {
	run, ok := f.runs[id]
	if !ok {
		return model.Run{}, fmt.Errorf("fake: %w: %s", store.ErrNotFound, id)
	}
	return run, nil
}

package store

import (
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/RafaSG13/flare/internal/model"
)

func sampleRun(ns float64) model.Run {
	return model.Run{
		Schema: model.SchemaV1,
		Benchmarks: []model.Benchmark{{
			Name: "BenchmarkA",
			Samples: []model.Sample{{
				Iterations: 1000,
				Metrics:    []model.Metric{{Name: model.MetricNsPerOp, Unit: "ns/op", Value: ns}},
			}},
		}},
	}
}

func TestDiskListEmpty(t *testing.T) {
	s := NewDisk(t.TempDir())

	ids, err := s.List()
	if err != nil {
		t.Fatalf("List on empty store: %v", err)
	}
	if len(ids) != 0 {
		t.Errorf("List = %v, want no IDs", ids)
	}
}

func TestDiskSaveGet(t *testing.T) {
	s := NewDisk(t.TempDir())
	want := sampleRun(100)

	id, err := s.Save(want)
	if err != nil {
		t.Fatalf("Save: %v", err)
	}
	got, err := s.Get(id)
	if err != nil {
		t.Fatalf("Get(%q): %v", id, err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Get = %+v, want %+v", got, want)
	}
}

func TestDiskListIsSorted(t *testing.T) {
	s := NewDisk(t.TempDir())

	a, err := s.Save(sampleRun(100))
	if err != nil {
		t.Fatal(err)
	}
	b, err := s.Save(sampleRun(200)) // different content: different hash, so a different ID
	if err != nil {
		t.Fatal(err)
	}

	ids, err := s.List()
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(ids) != 2 {
		t.Fatalf("List = %v, want 2 IDs", ids)
	}
	if !sort.StringsAreSorted(ids) {
		t.Errorf("List = %v, want ascending order", ids)
	}
	if !(contains(ids, a) && contains(ids, b)) {
		t.Errorf("List = %v, want it to contain %q and %q", ids, a, b)
	}
}

func TestDiskGetNotFound(t *testing.T) {
	s := NewDisk(t.TempDir())

	_, err := s.Get("no-existe")
	if !errors.Is(err, ErrNotFound) {
		t.Errorf("Get(missing) error = %v, want ErrNotFound", err)
	}
}

func TestDiskGetRejectsPathTraversal(t *testing.T) {
	s := NewDisk(t.TempDir())

	for _, id := range []string{"../x", "a/b", "..", ".", ""} {
		_, err := s.Get(id)
		if err == nil {
			t.Errorf("Get(%q) = nil error, want an error", id)
		}
		if errors.Is(err, ErrNotFound) {
			t.Errorf("Get(%q) reported ErrNotFound; an invalid ID is not a missing run", id)
		}
	}
}

func contains(ids []string, id string) bool {
	for _, x := range ids {
		if x == id {
			return true
		}
	}
	return false
}

func TestDiskSaveWritesMeta(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	root := t.TempDir()
	s := NewDisk(root)
	date := time.Date(2026, 1, 21, 9, 30, 15, 0, time.UTC)

	run := sampleRun(100)
	run.Meta = CollectMeta("v1", date)
	id, err := s.Save(run)
	if err != nil {
		t.Fatalf("Save: %v", err)
	}

	// The ID is built from Meta.Date, not from the clock.
	if !strings.HasPrefix(id, "20260121T093015Z-") {
		t.Errorf("id = %q, want prefix 20260121T093015Z-", id)
	}

	// Inspect the raw file so the test checks the JSON keys, not just the struct.
	raw, err := os.ReadFile(filepath.Join(root, ".flare", "runs", id+".json"))
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Meta map[string]any `json:"meta"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"date", "label", "host", "commit"} {
		if v, _ := doc.Meta[key].(string); v == "" {
			t.Errorf("meta.%s missing or empty in %s", key, raw)
		}
	}
}

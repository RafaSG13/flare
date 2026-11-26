package config

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func writeFile(t *testing.T, dir, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(dir, ".flare"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path(dir), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestLoad(t *testing.T) {
	tests := []struct {
		name    string
		content string // empty means no file
		want    Config
		wantErr bool
	}{
		{"no file", "", Default(), false},
		{"partial keeps defaults", `{"theme":"light","panels":["trend"]}`,
			Config{Theme: "light", Metric: "ns/op", Threshold: 5, Panels: []string{"trend"}}, false},
		{"zero threshold allowed", `{"threshold":0}`,
			Config{Theme: "flare", Metric: "ns/op"}, false},
		{"unknown field", `{"colour":"x"}`, Config{}, true},
		{"negative threshold", `{"threshold":-1}`, Config{}, true},
		{"empty panel", `{"panels":["a",""]}`, Config{}, true},
		{"invalid json", `{`, Config{}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			if tt.content != "" {
				writeFile(t, dir, tt.content)
			}
			got, err := Load(dir)
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestSaveLoadRoundTrip(t *testing.T) {
	dir := t.TempDir() // .flare/ does not exist yet: Save must create it
	want := Config{Theme: "light", DefaultChart: "trend", Metric: "B/op", Threshold: 2.5, Panels: []string{"trend", "bars"}}
	if err := Save(dir, want); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got, err := Load(dir)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestSaveRejectsInvalid(t *testing.T) {
	dir := t.TempDir()
	if err := Save(dir, Config{Threshold: -1}); err == nil {
		t.Error("got nil error, want error for negative threshold")
	}
	if _, err := os.Stat(path(dir)); err == nil {
		t.Error("got file written, want none")
	}
}

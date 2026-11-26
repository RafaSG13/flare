package importer_test

import (
	"io"
	"reflect"
	"strings"
	"testing"

	"github.com/RafaSG13/flare/internal/importer"
	"github.com/RafaSG13/flare/internal/model"
)

type fake string

func (f fake) Name() string                      { return string(f) }
func (fake) Import(io.Reader) (model.Run, error) { return model.Run{}, nil }

func TestRegistry(t *testing.T) {
	reg := importer.NewRegistry()
	reg.Register(fake("b"))
	reg.Register(fake("a"))

	if got, want := reg.Names(), []string{"a", "b"}; !reflect.DeepEqual(got, want) {
		t.Errorf("Names: got %v, want %v", got, want)
	}
	if imp, err := reg.Get("a"); err != nil || imp.Name() != "a" {
		t.Errorf("Get(a): got %v, %v, want importer a", imp, err)
	}
	_, err := reg.Get("nope")
	if err == nil || !strings.Contains(err.Error(), "a, b") {
		t.Errorf("Get(nope): got %v, want error listing a, b", err)
	}
}

func TestRegisterDuplicatePanics(t *testing.T) {
	reg := importer.NewRegistry()
	reg.Register(fake("a"))
	defer func() {
		if recover() == nil {
			t.Errorf("got no panic, want panic on duplicate name")
		}
	}()
	reg.Register(fake("a"))
}

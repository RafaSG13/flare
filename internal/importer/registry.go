package importer

import (
	"fmt"
	"sort"
	"strings"
)

// Registry maps format names to their Importer. It has no global state:
// callers create one with NewRegistry and register importers explicitly.
type Registry struct {
	m map[string]Importer
}

// NewRegistry returns an empty Registry.
func NewRegistry() *Registry {
	return &Registry{m: make(map[string]Importer)}
}

// Register adds imp under its Name. It panics if the name is already taken,
// because that is a programming error, not a runtime condition.
func (r *Registry) Register(imp Importer) {
	name := imp.Name()
	if _, ok := r.m[name]; ok {
		panic(fmt.Sprintf("importer: format %q registered twice", name))
	}
	r.m[name] = imp
}

// Get returns the Importer registered under name. The error for an unknown
// name lists the available formats.
func (r *Registry) Get(name string) (Importer, error) {
	imp, ok := r.m[name]
	if !ok {
		return nil, fmt.Errorf("importer: unknown format %q; available: %s", name, strings.Join(r.Names(), ", "))
	}
	return imp, nil
}

// Names returns the registered format names in alphabetical order.
func (r *Registry) Names() []string {
	names := make([]string, 0, len(r.m))
	for name := range r.m {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

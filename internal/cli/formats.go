package cli

import (
	"github.com/RafaSG13/flare/internal/importer"
	"github.com/RafaSG13/flare/internal/importer/gobench"
	"github.com/RafaSG13/flare/internal/importer/lighthouse"
)

// newImporters builds the registry of supported input formats. Registration
// is explicit (no init functions) so the set of formats is visible here.
func newImporters() *importer.Registry {
	reg := importer.NewRegistry()
	reg.Register(gobench.Importer{})
	reg.Register(lighthouse.Importer{})
	return reg
}

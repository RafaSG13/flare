package importer

import (
	"io"

	"github.com/RafaSG13/flare/internal/model"
)

// Importer translates the output of one external tool into a model.Run.
type Importer interface {
	// Name is the identifier used by the --format flag, e.g. "gobench".
	Name() string
	// Import reads the tool output from r and returns it as a model.Run.
	Import(r io.Reader) (model.Run, error)
}

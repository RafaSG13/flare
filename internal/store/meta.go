package store

import (
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/RafaSG13/flare/internal/model"
)

// CollectMeta gathers the metadata of a run being created now: the current
// short git commit and the host name. Whatever cannot be determined is left
// empty (for instance Commit outside a git repository), never an error.
//
// It is the caller's job (the CLI) to assign the result to Run.Meta before
// calling Save; Save does not collect anything itself.
func CollectMeta(label string, now time.Time) model.Meta {
	meta := model.Meta{Date: now.UTC(), Label: label}

	if out, err := exec.Command("git", "rev-parse", "--short", "HEAD").Output(); err == nil {
		meta.Commit = strings.TrimSpace(string(out))
	}
	if host, err := os.Hostname(); err == nil {
		meta.Host = host
	}
	return meta
}

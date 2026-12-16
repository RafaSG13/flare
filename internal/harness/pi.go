package harness

import (
	"io"

	"github.com/RafaSG13/flare/internal/trace"
)

type pi struct{}

func (pi) Name() string { return "pi" }

// Command builds the pi invocation. pi has no approval prompts, so AutoApprove
// needs no flag. Model must be "provider/id" (or a pattern pi can resolve).
func (pi) Command(cfg Config, prompt string) Cmd {
	flags := []string{"-p", "--mode", "json", "--no-session"}
	if cfg.Model != "" {
		flags = append(flags, "--model", cfg.Model)
	}
	if cfg.Effort != "" {
		flags = append(flags, "--thinking", cfg.Effort)
	}
	return command("pi", cfg, flags, prompt, false)
}

func (pi) Parse(r io.Reader) (trace.Trace, error) { return parsePiWire("pi", r) }

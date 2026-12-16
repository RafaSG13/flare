package harness

import (
	"io"

	"github.com/RafaSG13/flare/internal/trace"
)

type omp struct{}

func (omp) Name() string { return "omp" }

func (omp) Command(cfg Config, prompt string) Cmd {
	flags := []string{"-p", "--mode", "json", "--no-session"}
	if cfg.Model != "" {
		flags = append(flags, "--model", cfg.Model)
	}
	if cfg.Effort != "" {
		flags = append(flags, "--thinking", cfg.Effort)
	}
	if cfg.AutoApprove {
		flags = append(flags, "--auto-approve")
	}
	c := command("omp", cfg, flags, prompt, true)
	if cfg.BaseURL != "" {
		c.Env = []string{"ANTHROPIC_BASE_URL=" + cfg.BaseURL}
	}
	return c
}

func (omp) Parse(r io.Reader) (trace.Trace, error) { return parsePiWire("omp", r) }

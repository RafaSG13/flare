package harness

import (
	"io"
	"strings"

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
	if cfg.BaseURL == "" {
		return command("pi", cfg, flags, prompt, false)
	}
	// pi has no base-URL flag or variable; an extension overrides the provider.
	flags = append(flags, "-e", "$FLARE_HOME/proxy.ts")
	c := command("pi", cfg, flags, prompt, false)
	c.Env = []string{"FLARE_PROXY_URL=" + cfg.BaseURL, "FLARE_PROXY_PROVIDER=" + piProvider(cfg.Model)}
	c.Files = map[string]string{"proxy.ts": piProxyExtension}
	return c
}

// piProxyExtension points one provider of pi at the capture proxy.
const piProxyExtension = `export default function (pi: any) {
  pi.registerProvider(process.env.FLARE_PROXY_PROVIDER, { baseUrl: process.env.FLARE_PROXY_URL });
}
`

// piProvider returns the provider id of a "provider/model" name. A name
// without prefix is assumed to be an Anthropic model: with the capture proxy,
// pi users should pass "provider/model" for any other provider.
func piProvider(model string) string {
	if p, _, ok := strings.Cut(model, "/"); ok && p != "" {
		return p
	}
	return "anthropic"
}

func (pi) Parse(r io.Reader) (trace.Trace, error) { return parsePiWire("pi", r) }

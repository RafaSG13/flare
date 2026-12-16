package harness

import (
	"fmt"
	"io"
	"sort"
	"strings"

	"github.com/RafaSG13/flare/internal/trace"
)

// Config selects how a harness is run. Zero values mean "harness default".
type Config struct {
	Model       string   // harness-specific model name or pattern
	Effort      string   // reasoning effort: passed to --effort (claude-code) or --thinking (omp, pi)
	AutoApprove bool     // let the agent run every tool without asking; needed for Bash/Edit in headless mode
	Bin         string   // executable to run instead of the harness default
	BaseURL     string   // when set, route the model API traffic through this URL (the capture proxy)
	ExtraArgs   []string // appended verbatim before the prompt
}

// Cmd is a process to start. Args and Env values may contain $FLARE_HOME: the
// runner replaces it with a private directory that it first fills with Files
// (relative path -> content). Files lets a harness ship a config file without
// the package touching the disk.
type Cmd struct {
	Path  string
	Args  []string
	Env   []string          // KEY=VALUE, added to the inherited environment (minus the parent agent's session variables)
	Files map[string]string // written under $FLARE_HOME before the process starts
}

// Harness converts between Flare and one coding-agent CLI.
type Harness interface {
	// Name is the identifier used on the command line and in Trace.Harness.
	Name() string
	// Command returns the headless invocation that runs prompt and emits the
	// JSON event stream that Parse reads.
	Command(cfg Config, prompt string) Cmd
	// Parse converts the harness's event stream into a trace. It returns an
	// error when the stream is incomplete or reports a failed run.
	Parse(r io.Reader) (trace.Trace, error)
}

var registry = map[string]Harness{
	claudeCode{}.Name(): claudeCode{},
	omp{}.Name():        omp{},
	pi{}.Name():         pi{},
}

// Names returns the supported harness names, sorted.
func Names() []string {
	names := make([]string, 0, len(registry))
	for n := range registry {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

// Get returns the harness with the given name.
func Get(name string) (Harness, error) {
	h, ok := registry[name]
	if !ok {
		return nil, fmt.Errorf("harness: unknown harness %q (known: %s)", name, strings.Join(Names(), ", "))
	}
	return h, nil
}

// command assembles a Cmd: flags first, then ExtraArgs, then the prompt. With
// dashdash the prompt follows "--", so a prompt starting with "-" is not read
// as a flag and variadic flags in ExtraArgs cannot swallow it; pi rejects "--".
func command(defaultBin string, cfg Config, flags []string, prompt string, dashdash bool) Cmd {
	bin := cfg.Bin
	if bin == "" {
		bin = defaultBin
	}
	args := append([]string(nil), flags...)
	args = append(args, cfg.ExtraArgs...)
	if dashdash {
		args = append(args, "--")
	}
	args = append(args, prompt)
	return Cmd{Path: bin, Args: args}
}

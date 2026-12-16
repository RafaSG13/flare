package task

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/RafaSG13/flare/internal/harness"
	"github.com/RafaSG13/flare/internal/prompt"
	"github.com/RafaSG13/flare/internal/proxy"
	"github.com/RafaSG13/flare/internal/trace"
)

// Spec describes one run: which case, what to ask, and the directory the
// agent starts from.
type Spec struct {
	CaseID   string
	Prompt   string
	Template string // directory copied into the run's working directory; empty for an empty directory
	Upstream string // model API URL to capture through the proxy; empty runs without a proxy
}

// Result is the outcome of one run. Raw holds the harness's stdout and is
// filled even when Run fails, so a broken run can be inspected.
type Result struct {
	Trace    trace.Trace
	Raw      []byte
	Duration time.Duration
	Requests []proxy.Record // captured API requests; empty without Upstream. Filled even when Run fails.
}

// Exec starts cmd with dir as working directory and writes its stdout to
// stdout. It returns once the process has exited or ctx is done.
type Exec func(ctx context.Context, dir string, cmd harness.Cmd, stdout io.Writer) error

// Run executes spec with harness h and returns its trace. The working
// directory is a fresh copy of spec.Template, removed when Run returns. With
// spec.Upstream the harness is pointed at a private capture proxy for the
// duration of the run and the trace carries the request summaries. A non-zero
// exit, a timeout or an unparsable stream is an error.
func Run(ctx context.Context, h harness.Harness, cfg harness.Config, spec Spec, ex Exec) (Result, error) {
	dir, err := os.MkdirTemp("", "flare-case-")
	if err != nil {
		return Result{}, fmt.Errorf("task: %w", err)
	}
	defer os.RemoveAll(dir)
	if spec.Template != "" {
		if err := copyDir(spec.Template, dir); err != nil {
			return Result{}, fmt.Errorf("task: copy workdir: %w", err)
		}
	}

	var px *proxy.Proxy
	if spec.Upstream != "" {
		if px, err = proxy.Start(spec.Upstream); err != nil {
			return Result{}, fmt.Errorf("task: %w", err)
		}
		defer px.Close()
		cfg.BaseURL = px.URL()
	}

	cmd, cleanup, err := prepare(h.Command(cfg, spec.Prompt))
	if err != nil {
		return Result{}, fmt.Errorf("task: %w", err)
	}
	defer cleanup()

	var raw bytes.Buffer
	start := time.Now()
	execErr := ex(ctx, dir, cmd, &raw)
	res := Result{Raw: raw.Bytes(), Duration: time.Since(start)}
	if px != nil {
		res.Requests = px.Records()
	}

	tr, parseErr := h.Parse(bytes.NewReader(res.Raw))
	switch {
	case ctx.Err() != nil && execErr != nil:
		return res, fmt.Errorf("task: %s: %w", h.Name(), ctx.Err())
	case execErr != nil && parseErr != nil:
		return res, fmt.Errorf("task: %s: %w (%v)", h.Name(), execErr, parseErr)
	case execErr != nil:
		return res, fmt.Errorf("task: %s: %w", h.Name(), execErr)
	case parseErr != nil:
		return res, fmt.Errorf("task: %w", parseErr)
	}
	tr.CaseID = spec.CaseID
	tr.DurationMs = float64(res.Duration.Microseconds()) / 1000
	for _, r := range res.Requests {
		tr.Requests = append(tr.Requests, r.Summary())
	}
	tr.Context = context0(res.Requests)
	res.Trace = tr
	return res, nil
}

// context0 reads the harness's preamble from the first request that defines
// tools (harnesses may send side requests without them, such as title
// generation), else from the first Messages request.
func context0(recs []proxy.Record) *trace.Context {
	var first *trace.Context
	for _, r := range recs {
		c, ok := prompt.Parse(r.RequestBody)
		if !ok {
			continue
		}
		if r.Usage != nil {
			n := r.Usage.InputTokens + r.Usage.CacheReadTokens + r.Usage.CacheWriteTokens
			c.Tokens = &n
		}
		if c.Tools > 0 {
			return &c
		}
		if first == nil {
			first = &c
		}
	}
	return first
}

// prepare materializes cmd.Files in a private directory and substitutes
// $FLARE_HOME in the arguments and environment. The returned func removes the
// directory.
func prepare(cmd harness.Cmd) (harness.Cmd, func(), error) {
	if len(cmd.Files) == 0 {
		return cmd, func() {}, nil
	}
	home, err := os.MkdirTemp("", "flare-home-")
	if err != nil {
		return cmd, nil, err
	}
	cleanup := func() { os.RemoveAll(home) }
	for rel, content := range cmd.Files {
		if err := os.WriteFile(filepath.Join(home, filepath.Base(rel)), []byte(content), 0o600); err != nil {
			cleanup()
			return cmd, nil, err
		}
	}
	expand := func(s string) string {
		return os.Expand(s, func(name string) string {
			if name == "FLARE_HOME" {
				return home
			}
			return "$" + name
		})
	}
	out := cmd
	out.Args = make([]string, len(cmd.Args))
	for i, a := range cmd.Args {
		out.Args[i] = expand(a)
	}
	out.Env = make([]string, len(cmd.Env))
	for i, e := range cmd.Env {
		out.Env[i] = expand(e)
	}
	return out, cleanup, nil
}

// ExecOS is the Exec that starts a real process. On failure the error carries
// the tail of the process's stderr.
func ExecOS(ctx context.Context, dir string, cmd harness.Cmd, stdout io.Writer) error {
	c := exec.CommandContext(ctx, cmd.Path, cmd.Args...)
	c.Dir = dir
	c.Env = append(cleanEnv(os.Environ()), cmd.Env...)
	c.Stdout = stdout
	var stderr bytes.Buffer
	c.Stderr = &stderr
	c.WaitDelay = 5 * time.Second
	if err := c.Run(); err != nil {
		if tail := strings.TrimSpace(tailString(stderr.String(), 500)); tail != "" {
			return fmt.Errorf("%w: %s", err, tail)
		}
		return err
	}
	return nil
}

// parentAgentVars are environment variables that coding agents set for the
// processes they start: session ids, tool call ids, IPC sockets, "running
// inside an agent" flags. A harness launched by an agent would inherit them and
// could behave differently from one launched by hand, so they are removed and
// a run measures the same harness whoever starts it.
var parentAgentVars = []string{
	"CLAUDECODE", "CLAUDE_CODE_ENTRYPOINT", "CLAUDE_CODE_SSE_PORT",
	"OMPCODE", "OMP_BASH_SESSION",
	"PI_SESSION_FILE", "PI_SESSION_ID", "PI_TOOL_CALL_ID", "PI_TERMINAL_OWNER_PID",
	"PI_TOUCH_ID", "PI_TOUCH_SOCK", "PI_TOUCH_SYNC",
}

// cleanEnv returns env without parentAgentVars.
func cleanEnv(env []string) []string {
	out := make([]string, 0, len(env))
	for _, kv := range env {
		name, _, _ := strings.Cut(kv, "=")
		if !slices.Contains(parentAgentVars, name) {
			out = append(out, kv)
		}
	}
	return out
}

func tailString(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return "…" + s[len(s)-n:]
}

// copyDir copies the tree at src into the existing directory dst, preserving
// file modes and symlinks.
func copyDir(src, dst string) error {
	info, err := os.Stat(src)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return errors.New(src + " is not a directory")
	}
	return filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		switch {
		case d.IsDir():
			return os.MkdirAll(target, 0o755)
		case d.Type()&fs.ModeSymlink != 0:
			link, err := os.Readlink(p)
			if err != nil {
				return err
			}
			return os.Symlink(link, target)
		case d.Type().IsRegular():
			return copyFile(p, target)
		}
		return nil // sockets, devices: not part of a fixture
	})
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	info, err := in.Stat()
	if err != nil {
		return err
	}
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, info.Mode().Perm())
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

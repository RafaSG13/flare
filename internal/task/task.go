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
	"strings"
	"time"

	"github.com/RafaSG13/flare/internal/harness"
	"github.com/RafaSG13/flare/internal/trace"
)

// Spec describes one run: which case, what to ask, and the directory the
// agent starts from.
type Spec struct {
	CaseID   string
	Prompt   string
	Template string // directory copied into the run's working directory; empty for an empty directory
}

// Result is the outcome of one run. Raw holds the harness's stdout and is
// filled even when Run fails, so a broken run can be inspected.
type Result struct {
	Trace    trace.Trace
	Raw      []byte
	Duration time.Duration
}

// Exec starts cmd with dir as working directory and writes its stdout to
// stdout. It returns once the process has exited or ctx is done.
type Exec func(ctx context.Context, dir string, cmd harness.Cmd, stdout io.Writer) error

// Run executes spec with harness h and returns its trace. The working
// directory is a fresh copy of spec.Template, removed when Run returns. A
// non-zero exit, a timeout or an unparsable stream is an error.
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

	var raw bytes.Buffer
	start := time.Now()
	execErr := ex(ctx, dir, h.Command(cfg, spec.Prompt), &raw)
	res := Result{Raw: raw.Bytes(), Duration: time.Since(start)}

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
	res.Trace = tr
	return res, nil
}

// ExecOS is the Exec that starts a real process. On failure the error carries
// the tail of the process's stderr.
func ExecOS(ctx context.Context, dir string, cmd harness.Cmd, stdout io.Writer) error {
	c := exec.CommandContext(ctx, cmd.Path, cmd.Args...)
	c.Dir = dir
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

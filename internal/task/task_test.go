package task_test

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/RafaSG13/flare/internal/harness"
	"github.com/RafaSG13/flare/internal/task"
	"github.com/RafaSG13/flare/internal/trace"
)

// shHarness runs a shell script and treats its whole stdout as the answer.
type shHarness struct{ script string }

func (shHarness) Name() string { return "sh" }
func (h shHarness) Command(_ harness.Config, prompt string) harness.Cmd {
	return harness.Cmd{Path: "sh", Args: []string{"-c", h.script, "sh", prompt}}
}
func (shHarness) Parse(r io.Reader) (trace.Trace, error) {
	b, _ := io.ReadAll(r)
	return trace.Trace{Schema: trace.SchemaV1, Harness: "sh", Output: strings.TrimSpace(string(b))}, nil
}

func TestRunIsolatesWorkdir(t *testing.T) {
	tpl := t.TempDir()
	if err := os.WriteFile(filepath.Join(tpl, "marker.txt"), []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(tpl, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tpl, "sub", "x"), []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}

	// Prints the cwd, the template file and the prompt, then mutates the copy.
	h := shHarness{script: `pwd; cat marker.txt; echo " $1"; echo changed > marker.txt; rm sub/x`}
	res, err := task.Run(context.Background(), h, harness.Config{}, task.Spec{CaseID: "c1", Prompt: "ask", Template: tpl}, task.ExecOS)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	lines := strings.SplitN(res.Trace.Output, "\n", 2)
	if len(lines) != 2 || lines[1] != "hello ask" {
		t.Errorf("output %q, want cwd line then %q", res.Trace.Output, "hello ask")
	}
	if res.Trace.CaseID != "c1" {
		t.Errorf("CaseID %q, want c1", res.Trace.CaseID)
	}
	if b, _ := os.ReadFile(filepath.Join(tpl, "marker.txt")); string(b) != "hello" {
		t.Errorf("template marker.txt = %q, want it untouched", b)
	}
	if _, err := os.Stat(filepath.Join(tpl, "sub", "x")); err != nil {
		t.Errorf("template sub/x: %v, want it untouched", err)
	}
	if _, err := os.Stat(lines[0]); !os.IsNotExist(err) {
		t.Errorf("workdir %s still exists after Run (stat err %v)", lines[0], err)
	}
	if !strings.Contains(string(res.Raw), "hello") {
		t.Errorf("Raw %q, want the process stdout", res.Raw)
	}
}

func TestRunEmptyTemplateGivesEmptyDir(t *testing.T) {
	h := shHarness{script: `ls -A | wc -l`}
	res, err := task.Run(context.Background(), h, harness.Config{}, task.Spec{CaseID: "c", Prompt: "p"}, task.ExecOS)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if res.Trace.Output != "0" {
		t.Errorf("got %q files, want 0", res.Trace.Output)
	}
}

func TestRunErrors(t *testing.T) {
	tests := []struct {
		name string
		h    shHarness
		spec task.Spec
		ctx  func() (context.Context, context.CancelFunc)
		want string
	}{
		{"non-zero exit with stderr", shHarness{`echo boom >&2; exit 3`}, task.Spec{}, nil, "exit status 3: boom"},
		{"missing template", shHarness{`true`}, task.Spec{Template: "/nonexistent-flare-dir"}, nil, "task: copy workdir"},
		{"timeout", shHarness{`sleep 5`}, task.Spec{}, func() (context.Context, context.CancelFunc) {
			return context.WithTimeout(context.Background(), 100*time.Millisecond)
		}, "context deadline exceeded"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx, cancel := context.Background(), func() {}
			if tt.ctx != nil {
				ctx, cancel = tt.ctx()
			}
			defer cancel()
			_, err := task.Run(ctx, tt.h, harness.Config{}, tt.spec, task.ExecOS)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("got error %v, want containing %q", err, tt.want)
			}
		})
	}
}

func TestRunKeepsRawOnParseFailure(t *testing.T) {
	ex := func(_ context.Context, _ string, _ harness.Cmd, out io.Writer) error {
		_, _ = io.WriteString(out, "not json at all")
		return nil
	}
	h, err := harness.Get("omp")
	if err != nil {
		t.Fatal(err)
	}
	res, err := task.Run(context.Background(), h, harness.Config{}, task.Spec{CaseID: "c", Prompt: "p"}, ex)
	if err == nil || !strings.Contains(err.Error(), "omp:") {
		t.Fatalf("got error %v, want an omp parse error", err)
	}
	if string(res.Raw) != "not json at all" {
		t.Errorf("Raw %q, want the stdout kept for inspection", res.Raw)
	}
}

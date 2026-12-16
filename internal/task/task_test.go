package task_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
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

// proxyHarness reports cfg.BaseURL to the Exec through the environment and
// carries a file for $FLARE_HOME.
type proxyHarness struct{ files map[string]string }

func (proxyHarness) Name() string { return "px" }
func (h proxyHarness) Command(cfg harness.Config, prompt string) harness.Cmd {
	return harness.Cmd{Path: "cat", Args: []string{"$FLARE_HOME/a.txt"}, Env: []string{"BASE=" + cfg.BaseURL, "HOME_DIR=$FLARE_HOME", "KEEP=$OTHER"}, Files: h.files}
}
func (proxyHarness) Parse(r io.Reader) (trace.Trace, error) {
	b, _ := io.ReadAll(r)
	return trace.Trace{Schema: trace.SchemaV1, Harness: "px", Output: string(b)}, nil
}

func TestRunCapturesRequestsThroughProxy(t *testing.T) {
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(30 * time.Millisecond)
		io.WriteString(w, `{"answer":42}`)
	}))
	defer up.Close()

	// The fake process calls the API at the base URL it was configured with.
	ex := func(ctx context.Context, _ string, cmd harness.Cmd, out io.Writer) error {
		var base string
		for _, e := range cmd.Env {
			if v, ok := strings.CutPrefix(e, "BASE="); ok {
				base = v
			}
		}
		resp, err := http.Post(base+"/v1/messages", "application/json", strings.NewReader(`{"q":1}`))
		if err != nil {
			return err
		}
		resp.Body.Close()
		resp, err = http.Post(base+"/v1/messages", "application/json", strings.NewReader(`{"system":"<skills>\n- a: one\n</skills>","tools":[{"name":"read"}],"messages":[{"role":"user","content":"p"}]}`))
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		_, err = io.Copy(out, resp.Body)
		return err
	}
	res, err := task.Run(context.Background(), proxyHarness{files: map[string]string{"a.txt": "x"}}, harness.Config{}, task.Spec{CaseID: "c", Prompt: "p", Upstream: up.URL}, ex)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if res.Trace.Output != `{"answer":42}` {
		t.Errorf("output %q, want the proxied response", res.Trace.Output)
	}
	if len(res.Trace.Requests) != 2 || len(res.Requests) != 2 {
		t.Fatalf("got %d trace requests and %d records, want 2 each", len(res.Trace.Requests), len(res.Requests))
	}
	if c := res.Trace.Context; c == nil || c.Tools != 1 || len(c.Skills) != 1 || c.Skills[0].Name != "a" {
		t.Errorf("context %+v, want the request with tools (1 tool, skill a), not the first request", c)
	}
	r := res.Trace.Requests[0]
	if r.Method != "POST" || r.Path != "/v1/messages" || r.Status != 200 || r.RequestBytes != 7 || r.ResponseBytes != 13 || r.DurationMs < 25 {
		t.Errorf("request summary %+v", r)
	}
	if res.Requests[0].RequestBody != `{"q":1}` || res.Requests[0].ResponseBody != `{"answer":42}` {
		t.Errorf("record bodies %q %q", res.Requests[0].RequestBody, res.Requests[0].ResponseBody)
	}
}

func TestRunWithoutUpstreamHasNoProxy(t *testing.T) {
	ex := func(_ context.Context, _ string, cmd harness.Cmd, out io.Writer) error {
		io.WriteString(out, strings.Join(cmd.Env, ","))
		return nil
	}
	res, err := task.Run(context.Background(), proxyHarness{}, harness.Config{}, task.Spec{CaseID: "c", Prompt: "p"}, ex)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !strings.HasPrefix(res.Trace.Output, "BASE=,") || len(res.Requests) != 0 || res.Trace.Requests != nil {
		t.Errorf("output %q requests %d, want an empty base URL and no requests", res.Trace.Output, len(res.Requests))
	}
}

func TestRunExpandsFlareHome(t *testing.T) {
	var home string
	keptOther := false
	ex := func(ctx context.Context, dir string, cmd harness.Cmd, out io.Writer) error {
		home = filepath.Dir(cmd.Args[0])
		for _, e := range cmd.Env {
			if v, ok := strings.CutPrefix(e, "HOME_DIR="); ok && v != home {
				t.Errorf("env HOME_DIR=%q, want %q", v, home)
			}
			if e == "KEEP=$OTHER" {
				keptOther = true
			}
		}
		if !keptOther {
			t.Errorf("unknown variable $OTHER was rewritten in env %v, want it left alone", cmd.Env)
		}
		return task.ExecOS(ctx, dir, cmd, out)
	}
	res, err := task.Run(context.Background(), proxyHarness{files: map[string]string{"a.txt": "hello"}}, harness.Config{}, task.Spec{CaseID: "c", Prompt: "p"}, ex)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if res.Trace.Output != "hello" {
		t.Errorf("output %q, want the file written under $FLARE_HOME", res.Trace.Output)
	}
	if _, err := os.Stat(home); !os.IsNotExist(err) {
		t.Errorf("home %s still exists after Run (stat err %v)", home, err)
	}
}

func TestExecOSDropsParentAgentSession(t *testing.T) {
	t.Setenv("CLAUDECODE", "1")
	t.Setenv("PI_SESSION_ID", "parent")
	t.Setenv("FLARE_TEST_KEEP", "kept")
	var out strings.Builder
	cmd := harness.Cmd{Path: "sh", Args: []string{"-c", "env"}, Env: []string{"FLARE_TEST_ADDED=1"}}
	if err := task.ExecOS(context.Background(), t.TempDir(), cmd, &out); err != nil {
		t.Fatal(err)
	}
	env := "\n" + out.String()
	for _, gone := range []string{"\nCLAUDECODE=", "\nPI_SESSION_ID="} {
		if strings.Contains(env, gone) {
			t.Errorf("child environment has %s", strings.TrimSpace(gone))
		}
	}
	for _, kept := range []string{"\nFLARE_TEST_KEEP=kept", "\nFLARE_TEST_ADDED=1", "\nPATH="} {
		if !strings.Contains(env, kept) {
			t.Errorf("child environment lacks %s", strings.TrimSpace(kept))
		}
	}
}

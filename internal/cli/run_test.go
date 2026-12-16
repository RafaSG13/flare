package cli_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/RafaSG13/flare/internal/cli"
	"github.com/RafaSG13/flare/internal/trace"
)

var ompRead = func() string {
	p, err := filepath.Abs("../../testdata/raw/omp/read.jsonl")
	if err != nil {
		panic(err)
	}
	return p
}()

// fakeHarness writes an executable that records its arguments and listing of
// its working directory, then prints body.
func fakeHarness(t *testing.T, body string) (bin, argsFile, lsFile string) {
	t.Helper()
	dir := t.TempDir()
	argsFile, lsFile = filepath.Join(dir, "args"), filepath.Join(dir, "ls")
	script := "#!/bin/sh\nprintf '%s\\n' \"$@\" > '" + argsFile + "'\nls -A > '" + lsFile + "'\n" + body + "\n"
	bin = filepath.Join(dir, "fake")
	writeFile(t, bin, script)
	if err := os.Chmod(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	return bin, argsFile, lsFile
}

// experimentDir creates an experiment with one case whose workdir template
// holds go.mod, and returns the experiment path.
func experimentDir(t *testing.T, evaluators string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "tpl"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(dir, "tpl", "go.mod"), "module x\n")
	path := filepath.Join(dir, "exp.json")
	writeFile(t, path, `{"schema":"flare.experiment/v1","name":"e","workdir":"tpl","cases":[
		{"id":"go-version","prompt":"which version?","evaluators":[`+evaluators+`]}]}`)
	return path
}

func TestRunPass(t *testing.T) {
	bin, argsFile, lsFile := fakeHarness(t, "cat "+ompRead)
	exp := experimentDir(t, `{"type":"contains","value":"1.27.4"},{"type":"tool_called","tool":"read"}`)
	out := t.TempDir()

	var stdout, stderr bytes.Buffer
	code := cli.Run([]string{"run", "-harness", "omp", "-bin", bin, "-model", "haiku", "-effort", "low", "-out", out, exp}, &stdout, &stderr)
	if code != cli.ExitOK {
		t.Fatalf("exit %d, stdout %q stderr %q", code, stdout.String(), stderr.String())
	}
	for _, want := range []string{"run: harness omp, 1 cases", "case go-version: PASS (2/2 passed) in ", "summary: 1/1 cases passed, 0 failed, 0 errors"} {
		if !strings.Contains(stdout.String(), want) {
			t.Errorf("stdout missing %q:\n%s", want, stdout.String())
		}
	}

	if want := "  metrics: 1 tool calls (0 failed) · 39.8k tokens (in 6, out 56)\n"; !strings.Contains(stdout.String(), want) {
		t.Errorf("stdout missing %q:\n%s", want, stdout.String())
	}
	if _, err := os.Stat(filepath.Join(out, "go-version.metrics.json")); err != nil {
		t.Errorf("metrics file: %v", err)
	}

	args, _ := os.ReadFile(argsFile)
	if want := "-p\n--mode\njson\n--no-session\n--model\nhaiku\n--thinking\nlow\n--\nwhich version?\n"; string(args) != want {
		t.Errorf("harness args %q, want %q", args, want)
	}
	if ls, _ := os.ReadFile(lsFile); string(ls) != "go.mod\n" {
		t.Errorf("workdir listing %q, want the template (go.mod) resolved relative to the experiment file", ls)
	}

	f, err := os.Open(filepath.Join(out, "go-version.trace.json"))
	if err != nil {
		t.Fatalf("trace file: %v", err)
	}
	defer f.Close()
	tr, err := trace.Load(f)
	if err != nil || tr.CaseID != "go-version" || tr.Harness != "omp" || tr.Output != "1.27.4" {
		t.Errorf("trace %+v, err %v, want case go-version harness omp output 1.27.4", tr, err)
	}
	if raw, err := os.ReadFile(filepath.Join(out, "go-version.raw.jsonl")); err != nil || len(raw) == 0 {
		t.Errorf("raw file: %v (%d bytes), want the harness stdout", err, len(raw))
	}
}

func TestRunEvaluatorFailure(t *testing.T) {
	bin, _, _ := fakeHarness(t, "cat "+ompRead)
	exp := experimentDir(t, `{"type":"contains","value":"9.9.9"}`)
	var stdout, stderr bytes.Buffer
	code := cli.Run([]string{"run", "-harness", "omp", "-bin", bin, "-out", t.TempDir(), exp}, &stdout, &stderr)
	if code != cli.ExitFail {
		t.Errorf("exit %d, want ExitFail; stdout %q", code, stdout.String())
	}
	if !strings.Contains(stdout.String(), "summary: 0/1 cases passed, 1 failed, 0 errors") {
		t.Errorf("stdout:\n%s", stdout.String())
	}
}

func TestRunHarnessErrorKeepsRaw(t *testing.T) {
	bin, _, _ := fakeHarness(t, "echo partial; echo 'No API key' >&2; exit 3")
	exp := experimentDir(t, `{"type":"no_tool_errors"}`)
	out := t.TempDir()
	var stdout, stderr bytes.Buffer
	code := cli.Run([]string{"run", "-harness", "omp", "-bin", bin, "-out", out, exp}, &stdout, &stderr)
	if code != cli.ExitError {
		t.Errorf("exit %d, want ExitError", code)
	}
	for _, want := range []string{"case go-version: ERROR", "exit status 3: No API key", "1 errors"} {
		if !strings.Contains(stdout.String(), want) {
			t.Errorf("stdout missing %q:\n%s", want, stdout.String())
		}
	}
	if raw, _ := os.ReadFile(filepath.Join(out, "go-version.raw.jsonl")); string(raw) != "partial\n" {
		t.Errorf("raw %q, want the partial stdout kept", raw)
	}
	if _, err := os.Stat(filepath.Join(out, "go-version.trace.json")); !os.IsNotExist(err) {
		t.Errorf("trace file exists for a failed run (stat err %v)", err)
	}
}

func TestRunUsageErrors(t *testing.T) {
	exp := experimentDir(t, `{"type":"no_tool_errors"}`)
	tests := []struct {
		name string
		args []string
		want string
	}{
		{"no harness", []string{"run", exp}, "flare: run: -harness is required"},
		{"unknown harness", []string{"run", "-harness", "nope", exp}, `unknown harness "nope" (known: claude-code, omp, pi)`},
		{"no experiment", []string{"run", "-harness", "omp"}, "flare: run: want 1 experiment file"},
		{"unknown case", []string{"run", "-harness", "omp", "-case", "zzz", exp}, `has no case "zzz"`},
		{"bad experiment", []string{"run", "-harness", "omp", "../../testdata/experiment/invalid.json"}, "experiment:"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := cli.Run(tt.args, &stdout, &stderr); code != cli.ExitError {
				t.Errorf("exit %d, want ExitError", code)
			}
			if !strings.Contains(stderr.String(), tt.want) {
				t.Errorf("stderr %q, want containing %q", stderr.String(), tt.want)
			}
		})
	}
}

func TestConvert(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := cli.Run([]string{"convert", "-harness", "claude-code", "-case", "greet", "../../testdata/raw/claude-code/skill.jsonl"}, &stdout, &stderr)
	if code != cli.ExitOK {
		t.Fatalf("exit %d, stderr %q", code, stderr.String())
	}
	tr, err := trace.Load(&stdout)
	if err != nil {
		t.Fatalf("output is not a valid trace: %v", err)
	}
	if tr.CaseID != "greet" || tr.Output != "Ahoy, matey" {
		t.Errorf("got case %q output %q, want greet / Ahoy, matey", tr.CaseID, tr.Output)
	}
}

func TestConvertErrors(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want string
	}{
		{"no harness", []string{"convert", ompRead}, "-harness is required"},
		{"no file", []string{"convert", "-harness", "omp"}, "want 1 raw stream file"},
		{"wrong harness for stream", []string{"convert", "-harness", "claude-code", ompRead}, "claude-code: stream ended without a result event"},
		{"missing file", []string{"convert", "-harness", "omp", "nope.jsonl"}, "nope.jsonl"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := cli.Run(tt.args, &stdout, &stderr); code != cli.ExitError {
				t.Errorf("exit %d, want ExitError", code)
			}
			if !strings.Contains(stderr.String(), tt.want) {
				t.Errorf("stderr %q, want containing %q", stderr.String(), tt.want)
			}
		})
	}
}

func TestRunCapturesRequests(t *testing.T) {
	if _, err := exec.LookPath("curl"); err != nil {
		t.Skip("curl not available")
	}
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, `{"ok":1}`) }))
	defer up.Close()

	// The fake harness calls the API where ANTHROPIC_BASE_URL points, like omp does.
	bin, _, _ := fakeHarness(t, `curl -s -X POST -d '{"q":1}' "$ANTHROPIC_BASE_URL/v1/messages" >/dev/null; cat `+ompRead)
	exp := experimentDir(t, `{"type":"contains","value":"1.27.4"}`)
	out := t.TempDir()

	var stdout, stderr bytes.Buffer
	code := cli.Run([]string{"run", "-harness", "omp", "-bin", bin, "-upstream", up.URL, "-out", out, exp}, &stdout, &stderr)
	if code != cli.ExitOK {
		t.Fatalf("exit %d, stdout %q stderr %q", code, stdout.String(), stderr.String())
	}
	if !strings.Contains(stdout.String(), ", 1 requests (") {
		t.Errorf("stdout missing the request summary:\n%s", stdout.String())
	}
	raw, err := os.ReadFile(filepath.Join(out, "go-version.requests.jsonl"))
	if err != nil || !strings.Contains(string(raw), `"request_body":"{\"q\":1}"`) || !strings.Contains(string(raw), `"response_body":"{\"ok\":1}"`) {
		t.Errorf("requests file %q (err %v), want the raw request and response", raw, err)
	}
	f, _ := os.Open(filepath.Join(out, "go-version.trace.json"))
	defer f.Close()
	tr, err := trace.Load(f)
	if err != nil || len(tr.Requests) != 1 || tr.Requests[0].Path != "/v1/messages" || tr.Requests[0].Status != 200 {
		t.Errorf("trace requests %+v (err %v), want the one captured call", tr.Requests, err)
	}
}

func TestRunWithoutProxyDoesNotCapture(t *testing.T) {
	bin, _, _ := fakeHarness(t, `echo "base=${ANTHROPIC_BASE_URL:-none}" >&2; cat `+ompRead)
	exp := experimentDir(t, `{"type":"contains","value":"1.27.4"}`)
	out := t.TempDir()
	var stdout, stderr bytes.Buffer
	code := cli.Run([]string{"run", "-harness", "omp", "-bin", bin, "-proxy=false", "-out", out, exp}, &stdout, &stderr)
	if code != cli.ExitOK || strings.Contains(stdout.String(), "requests (") {
		t.Fatalf("exit %d, stdout %q", code, stdout.String())
	}
	if _, err := os.Stat(filepath.Join(out, "go-version.requests.jsonl")); !os.IsNotExist(err) {
		t.Errorf("requests file exists without a proxy (stat err %v)", err)
	}
}

const metricsTrace = "../../testdata/trace/go-version-metrics.json"

func TestMetricsText(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := cli.Run([]string{"metrics", metricsTrace}, &stdout, &stderr); code != cli.ExitOK {
		t.Fatalf("exit %d, stderr %q", code, stderr.String())
	}
	for _, want := range []string{
		"go-version (claude-code) 4.5s",
		"tools    2 calls, 1 errors (50% failed): Bash 1 (1 failed), Read 1",
		"tokens   51.9k total: in 4, out 106, cache read 34.8k, cache write 17.0k (harness)",
		"api      2 requests, 0 failed; latency mean 800ms p95 1s max 1s; ttfb mean 600ms p95 800ms",
		"output per response: mean 53, max 71 tokens (2 responses)",
		"api requests 6.0 KB / responses 768 B, tools in 53 B / out 24 B, answer 6 chars",
	} {
		if !strings.Contains(stdout.String(), want) {
			t.Errorf("output missing %q:\n%s", want, stdout.String())
		}
	}
}

func TestMetricsJSON(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := cli.Run([]string{"metrics", "-json", metricsTrace, "../../testdata/trace/go-version-fail.json"}, &stdout, &stderr); code != cli.ExitOK {
		t.Fatalf("exit %d, stderr %q", code, stderr.String())
	}
	var got []struct {
		Tools  struct{ Calls, Errors int }
		Tokens *struct{ Total int64 }
		API    *struct{ Requests int }
	}
	if err := json.Unmarshal(stdout.Bytes(), &got); err != nil || len(got) != 2 {
		t.Fatalf("output %q: %v, want a JSON array of 2", stdout.String(), err)
	}
	if got[0].Tools.Calls != 2 || got[0].Tokens == nil || got[0].Tokens.Total != 51910 || got[0].API == nil || got[0].API.Requests != 2 {
		t.Errorf("first %+v", got[0])
	}
	if got[1].Tokens != nil || got[1].API != nil || got[1].Tools.Errors != 1 {
		t.Errorf("second %+v, want unknown tokens and API, 1 tool error", got[1])
	}
}

func TestMetricsErrors(t *testing.T) {
	tests := []struct {
		name, want string
		args       []string
	}{
		{"no files", "want at least 1 trace file", []string{"metrics"}},
		{"missing file", "nope.json", []string{"metrics", "nope.json"}},
		{"not a trace", "trace:", []string{"metrics", "../../testdata/experiment/repo-qa.json"}},
	}
	for _, tt := range tests {
		var stdout, stderr bytes.Buffer
		if code := cli.Run(tt.args, &stdout, &stderr); code != cli.ExitError || !strings.Contains(stderr.String(), tt.want) {
			t.Errorf("%s: exit %d stderr %q, want ExitError containing %q", tt.name, code, stderr.String(), tt.want)
		}
	}
}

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
	"github.com/RafaSG13/flare/internal/runlog"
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
	for _, want := range []string{"run: harness omp, 1 cases x 1 samples", "case go-version: PASS (2/2 passed, score 1.00) in ", "summary: 1/1 samples passed, 0 failed, 0 errors (omp haiku/low)"} {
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
	if !strings.Contains(stdout.String(), "summary: 0/1 samples passed, 1 failed, 0 errors") {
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

func TestRunSamplesAndManifest(t *testing.T) {
	bin, _, _ := fakeHarness(t, "cat "+ompRead)
	exp := experimentDir(t, `{"type":"contains","value":"1.27.4"}`)
	out := t.TempDir()
	var stdout, stderr bytes.Buffer
	code := cli.Run([]string{"run", "-harness", "omp", "-bin", bin, "-n", "2", "-label", "baseline", "-proxy=false", "-out", out, exp}, &stdout, &stderr)
	if code != cli.ExitOK {
		t.Fatalf("exit %d, stdout %q stderr %q", code, stdout.String(), stderr.String())
	}
	for _, want := range []string{"1 cases x 2 samples", "case go-version#1: PASS", "case go-version#2: PASS", "summary: 2/2 samples passed, 0 failed, 0 errors (baseline)"} {
		if !strings.Contains(stdout.String(), want) {
			t.Errorf("stdout missing %q:\n%s", want, stdout.String())
		}
	}

	f, err := os.Open(filepath.Join(out, "run.json"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	m, err := runlog.Load(f)
	if err != nil {
		t.Fatalf("manifest: %v", err)
	}
	if m.Experiment != "e" || m.Label != "baseline" || m.Harness != "omp" || m.Samples != 2 || m.Proxy || len(m.Cases) != 2 {
		t.Errorf("manifest %+v", m)
	}
	c := m.Cases[1]
	if c.ID != "go-version" || c.Sample != 2 || c.Status != runlog.StatusPass || c.Trace != "go-version.2.trace.json" || len(c.Results) != 1 || !c.Results[0].Passed {
		t.Errorf("second sample %+v", c)
	}
	for _, name := range []string{c.Trace, c.Raw, c.Metrics} {
		if _, err := os.Stat(filepath.Join(out, name)); err != nil {
			t.Errorf("file %q listed in the manifest: %v", name, err)
		}
	}
}

func TestRunManifestRecordsErrorsAndFailures(t *testing.T) {
	bin, _, _ := fakeHarness(t, "echo 'No API key' >&2; exit 3")
	exp := experimentDir(t, `{"type":"no_tool_errors"}`)
	out := t.TempDir()
	var stdout, stderr bytes.Buffer
	cli.Run([]string{"run", "-harness", "omp", "-bin", bin, "-proxy=false", "-out", out, exp}, &stdout, &stderr)
	f, _ := os.Open(filepath.Join(out, "run.json"))
	defer f.Close()
	m, err := runlog.Load(f)
	if err != nil || len(m.Cases) != 1 || m.Cases[0].Status != runlog.StatusError || !strings.Contains(m.Cases[0].Error, "No API key") || m.Cases[0].Trace != "" {
		t.Errorf("manifest %+v (err %v), want one error sample without a trace", m, err)
	}
}

func TestReportComparesRuns(t *testing.T) {
	rightBin, _, _ := fakeHarness(t, "cat "+ompRead)
	wrongBin, _, _ := fakeHarness(t, "sed 's/1\\.27\\.4/9.9.9/g' "+ompRead)
	exp := experimentDir(t, `{"type":"contains","value":"1.27.4"}`)
	good, bad := t.TempDir(), t.TempDir()
	var stdout, stderr bytes.Buffer
	for _, r := range []struct{ dir, bin, label string }{{good, rightBin, "good"}, {bad, wrongBin, "bad"}} {
		cli.Run([]string{"run", "-harness", "omp", "-bin", r.bin, "-n", "2", "-label", r.label, "-proxy=false", "-out", r.dir, exp}, &stdout, &stderr)
	}

	stdout.Reset()
	// Given in the "wrong" order: the ranking must still put the passing run first.
	if code := cli.Run([]string{"report", bad, good}, &stdout, &stderr); code != cli.ExitOK {
		t.Fatalf("exit %d stderr %q", code, stderr.String())
	}
	out := stdout.String()
	for _, want := range []string{
		"Experiment e: 2 configurations, 1 case",
		"  1  good",
		"  2  bad",
		"2/2",
		`bad, case go-version: evaluator "contains" failed in 2 of 2 samples: output does not contain "1.27.4"`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("report missing %q:\n%s", want, out)
		}
	}
	if strings.Index(out, "  1  good") > strings.Index(out, "  2  bad") {
		t.Errorf("good not ranked before bad:\n%s", out)
	}

	stdout.Reset()
	if code := cli.Run([]string{"report", "-format", "json", good, bad}, &stdout, &stderr); code != cli.ExitOK {
		t.Fatalf("json exit %d", code)
	}
	var rep struct {
		Experiment string
		Configs    []struct {
			Rank     int
			Label    string
			PassRate float64 `json:"pass_rate"`
		}
	}
	if err := json.Unmarshal(stdout.Bytes(), &rep); err != nil || rep.Experiment != "e" || len(rep.Configs) != 2 || rep.Configs[0].Label != "good" || rep.Configs[1].PassRate != 0 {
		t.Errorf("json report %+v (err %v)", rep, err)
	}

	stdout.Reset()
	if code := cli.Run([]string{"report", "-format", "markdown", good}, &stdout, &stderr); code != cli.ExitOK || !strings.Contains(stdout.String(), "# Flare report: e") {
		t.Errorf("markdown exit %d:\n%s", code, stdout.String())
	}
}

func TestReportErrors(t *testing.T) {
	notARun := t.TempDir()
	tests := []struct {
		name, want string
		args       []string
	}{
		{"no dirs", "want at least 1 run directory", []string{"report"}},
		{"bad format", `unknown format "xml"`, []string{"report", "-format", "xml", notARun}},
		{"not a run dir", "is it a `flare run` output directory?", []string{"report", notARun}},
	}
	for _, tt := range tests {
		var stdout, stderr bytes.Buffer
		if code := cli.Run(tt.args, &stdout, &stderr); code != cli.ExitError || !strings.Contains(stderr.String(), tt.want) {
			t.Errorf("%s: exit %d stderr %q, want ExitError containing %q", tt.name, code, stderr.String(), tt.want)
		}
	}

	// Runs of different experiments cannot be compared.
	bin, _, _ := fakeHarness(t, "cat "+ompRead)
	a, b := t.TempDir(), t.TempDir()
	expA := experimentDir(t, `{"type":"no_tool_errors"}`)
	expB := filepath.Join(t.TempDir(), "other.json")
	writeFile(t, expB, `{"schema":"flare.experiment/v1","name":"other","cases":[{"id":"x","prompt":"p","evaluators":[{"type":"no_tool_errors"}]}]}`)
	var stdout, stderr bytes.Buffer
	cli.Run([]string{"run", "-harness", "omp", "-bin", bin, "-proxy=false", "-out", a, expA}, &stdout, &stderr)
	cli.Run([]string{"run", "-harness", "omp", "-bin", bin, "-proxy=false", "-out", b, expB}, &stdout, &stderr)
	stderr.Reset()
	if code := cli.Run([]string{"report", a, b}, &stdout, &stderr); code != cli.ExitError || !strings.Contains(stderr.String(), `different experiments: "e" and "other"`) {
		t.Errorf("exit %d stderr %q", code, stderr.String())
	}
}

// twoCaseExperiment has a case "clean" and a case "noisy" whose prompts start
// with their ids, both requiring the answer 1.27.4.
func twoCaseExperiment(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "exp.json")
	ev := `[{"type":"contains","value":"1.27.4","required":true}]`
	writeFile(t, path, `{"schema":"flare.experiment/v1","name":"e","cases":[
		{"id":"clean","prompt":"clean question","evaluators":`+ev+`},
		{"id":"noisy","prompt":"noisy question","evaluators":`+ev+`}]}`)
	return path
}

// noisyHarness answers 1.27.4 to "clean" every time and to "noisy" every other
// time.
func noisyHarness(t *testing.T) string {
	t.Helper()
	counter := filepath.Join(t.TempDir(), "count")
	body := `for p; do :; done
case "$p" in
noisy*)
  n=$(cat ` + counter + ` 2>/dev/null || echo 0); n=$((n+1)); echo $n > ` + counter + `
  if [ $((n % 2)) = 0 ]; then sed 's/1\.27\.4/9.9.9/g' ` + ompRead + `; else cat ` + ompRead + `; fi;;
*) cat ` + ompRead + `;;
esac`
	bin, _, _ := fakeHarness(t, body)
	return bin
}

func loadRunDir(t *testing.T, dir string) runlog.Manifest {
	t.Helper()
	f, err := os.Open(filepath.Join(dir, "run.json"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	m, err := runlog.Load(f)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func countByCase(m runlog.Manifest) map[string]int {
	n := map[string]int{}
	for _, c := range m.Cases {
		n[c.ID]++
	}
	return n
}

func TestRunMoreAddsSamples(t *testing.T) {
	bin := noisyHarness(t)
	exp := twoCaseExperiment(t)
	out := t.TempDir()
	run := func(args ...string) (int, string, string) {
		var stdout, stderr bytes.Buffer
		code := cli.Run(append([]string{"run", "-harness", "omp", "-bin", bin, "-out", out}, append(args, exp)...), &stdout, &stderr)
		return code, stdout.String(), stderr.String()
	}

	run("-n", "2")
	if code, _, stderr := run("-n", "2"); code != cli.ExitError || !strings.Contains(stderr, "already holds a run") {
		t.Errorf("rerun into the same -out: exit %d stderr %q, want a refusal that points to -more", code, stderr)
	}
	if code, _, stderr := run("-more", "-model", "other"); code != cli.ExitError || !strings.Contains(stderr, "model was , now other") {
		t.Errorf("-more with another model: exit %d stderr %q, want a configuration mismatch", code, stderr)
	}

	run("-more", "-n", "2")
	m := loadRunDir(t, out)
	if n := countByCase(m); n["clean"] != 4 || n["noisy"] != 4 || m.Samples != 4 {
		t.Fatalf("after -more: %v samples %d, want 4 per case", n, m.Samples)
	}
	seen := map[string]bool{}
	for _, c := range m.Cases {
		key := c.ID + "#" + string(rune('0'+c.Sample))
		if seen[key] {
			t.Errorf("sample %s recorded twice", key)
		}
		seen[key] = true
		if _, err := os.Stat(filepath.Join(out, c.Trace)); err != nil {
			t.Errorf("trace of %s: %v", key, err)
		}
	}
}

func TestRunAdaptiveSpendsBudgetOnNoisyCases(t *testing.T) {
	bin := noisyHarness(t)
	exp := twoCaseExperiment(t)
	out := t.TempDir()
	var stdout, stderr bytes.Buffer
	code := cli.Run([]string{"run", "-harness", "omp", "-bin", bin, "-out", out, "-budget", "12", exp}, &stdout, &stderr)
	if code != cli.ExitFail {
		t.Fatalf("exit %d, stderr %q, want ExitFail (the noisy case fails half the time)", code, stderr.String())
	}
	n := countByCase(loadRunDir(t, out))
	if n["clean"]+n["noisy"] != 12 {
		t.Errorf("samples %v, want the whole budget of 12 spent", n)
	}
	if n["clean"] < 2 || n["noisy"] <= n["clean"] {
		t.Errorf("samples %v, want at least the pilot on clean and more on noisy", n)
	}
	if !strings.Contains(stdout.String(), "sampling: stopped after 12 samples (budget spent)") {
		t.Errorf("stdout:\n%s", stdout.String())
	}
}

func TestRunAdaptiveStopsWhenTheIntervalIsNarrowEnough(t *testing.T) {
	bin := noisyHarness(t)
	exp := twoCaseExperiment(t)
	out := t.TempDir()
	var stdout, stderr bytes.Buffer
	cli.Run([]string{"run", "-harness", "omp", "-bin", bin, "-out", out, "-budget", "40", "-target-ci", "0.4", exp}, &stdout, &stderr)
	n := countByCase(loadRunDir(t, out))
	if n["clean"]+n["noisy"] != 6 {
		t.Errorf("samples %v, want only the pilot (6): the interval is already within ±0.4", n)
	}
	if !strings.Contains(stdout.String(), "sampling: stopped after 6 samples (score interval is ±") {
		t.Errorf("stdout:\n%s", stdout.String())
	}
}

func TestRunAdaptiveUsageErrors(t *testing.T) {
	exp := twoCaseExperiment(t)
	tests := []struct {
		name string
		args []string
		want string
	}{
		{"n with budget", []string{"-budget", "10", "-n", "3"}, "alternatives"},
		{"pilot without budget", []string{"-pilot", "3"}, "need -budget"},
		{"vs without budget", []string{"-vs", "x"}, "need -budget"},
		{"budget below pilot", []string{"-budget", "3"}, "cannot cover the pilot"},
		{"vs of another experiment", []string{"-budget", "10", "-vs", t.TempDir()}, "run.json"},
	}
	for _, tt := range tests {
		var stdout, stderr bytes.Buffer
		code := cli.Run(append([]string{"run", "-harness", "omp", "-out", t.TempDir()}, append(tt.args, exp)...), &stdout, &stderr)
		if code != cli.ExitError || !strings.Contains(stderr.String(), tt.want) {
			t.Errorf("%s: exit %d stderr %q, want ExitError mentioning %q", tt.name, code, stderr.String(), tt.want)
		}
	}
}

func TestRunAdaptiveStopsWhenTheReferenceIsSettled(t *testing.T) {
	exp := twoCaseExperiment(t)
	wrong, _, _ := fakeHarness(t, "sed 's/1\\.27\\.4/9.9.9/g' "+ompRead)
	right, _, _ := fakeHarness(t, "cat "+ompRead)
	ref := t.TempDir()
	var stdout, stderr bytes.Buffer
	cli.Run([]string{"run", "-harness", "omp", "-bin", wrong, "-out", ref, "-n", "3", "-label", "wrong", exp}, &stdout, &stderr)

	out := t.TempDir()
	stdout.Reset()
	cli.Run([]string{"run", "-harness", "omp", "-bin", right, "-out", out, "-budget", "40", "-vs", ref, exp}, &stdout, &stderr)
	n := countByCase(loadRunDir(t, out))
	if n["clean"]+n["noisy"] != 6 {
		t.Errorf("samples %v, want only the pilot (6): the gap to an all-wrong reference is already clear", n)
	}
	if !strings.Contains(stdout.String(), "reference 1 is settled") {
		t.Errorf("stdout:\n%s", stdout.String())
	}
}

func TestRunTagsSelectCases(t *testing.T) {
	path := filepath.Join(t.TempDir(), "exp.json")
	writeFile(t, path, `{"schema":"flare.experiment/v1","name":"e","evaluators":[{"type":"no_tool_errors"}],"cases":[
		{"id":"a","prompt":"p","tags":["train"]},
		{"id":"b","prompt":"p","tags":["holdout"]}]}`)
	bin, _, _ := fakeHarness(t, "cat "+ompRead)
	out := t.TempDir()
	var stdout, stderr bytes.Buffer
	if code := cli.Run([]string{"run", "-harness", "omp", "-bin", bin, "-out", out, "-tag", "holdout", path}, &stdout, &stderr); code != cli.ExitOK {
		t.Fatalf("exit %d, stderr %q", code, stderr.String())
	}
	if n := countByCase(loadRunDir(t, out)); n["a"] != 0 || n["b"] != 1 {
		t.Errorf("samples %v, want only the holdout case", n)
	}
	stderr.Reset()
	if code := cli.Run([]string{"run", "-harness", "omp", "-bin", bin, "-out", t.TempDir(), "-tag", "train", "-exclude-tag", "train", path}, &stdout, &stderr); code != cli.ExitError || !strings.Contains(stderr.String(), "no case of experiment") {
		t.Errorf("empty selection: exit %d stderr %q", code, stderr.String())
	}
}

func TestRunStopsAtTokenCap(t *testing.T) {
	bin, _, _ := fakeHarness(t, "cat "+ompRead) // 39.8k tokens per sample
	exp := experimentDir(t, `{"type":"no_tool_errors"}`)
	out := t.TempDir()
	var stdout, stderr bytes.Buffer
	cli.Run([]string{"run", "-harness", "omp", "-bin", bin, "-out", out, "-n", "5", "-max-tokens", "50000", exp}, &stdout, &stderr)
	if n := countByCase(loadRunDir(t, out)); n["go-version"] != 2 {
		t.Errorf("samples %v, want 2: the second crosses the cap and no third starts", n)
	}
	for _, want := range []string{"sampling: stopped after 2 of 5 samples (token cap reached", "tokens: 79"} {
		if !strings.Contains(stdout.String(), want) {
			t.Errorf("stdout missing %q:\n%s", want, stdout.String())
		}
	}

	out = t.TempDir()
	stdout.Reset()
	cli.Run([]string{"run", "-harness", "omp", "-bin", bin, "-out", out, "-budget", "10", "-pilot", "1", "-max-tokens", "100000", exp}, &stdout, &stderr)
	if n := countByCase(loadRunDir(t, out)); n["go-version"] != 3 {
		t.Errorf("adaptive samples %v, want 3 (cap 100k at 39.8k each)", n)
	}
	if !strings.Contains(stdout.String(), "token cap reached") {
		t.Errorf("stdout:\n%s", stdout.String())
	}
}

func TestRunMoreRefusesAChangedCase(t *testing.T) {
	bin, _, _ := fakeHarness(t, "cat "+ompRead)
	exp := experimentDir(t, `{"type":"contains","value":"1.27.4"}`)
	out := t.TempDir()
	run := func(args ...string) (int, string) {
		var stdout, stderr bytes.Buffer
		code := cli.Run(append([]string{"run", "-harness", "omp", "-bin", bin, "-out", out}, append(args, exp)...), &stdout, &stderr)
		return code, stderr.String()
	}
	if code, stderr := run(); code != cli.ExitOK {
		t.Fatalf("first run: exit %d, stderr %q", code, stderr)
	}
	if code, stderr := run("-more"); code != cli.ExitOK {
		t.Fatalf("-more of an unchanged case: exit %d, stderr %q", code, stderr)
	}
	expDir := filepath.Dir(exp)
	writeFile(t, filepath.Join(expDir, "tpl", "AGENTS.md"), "a hint\n")
	if code, stderr := run("-more"); code != cli.ExitError || !strings.Contains(stderr, "its workdir template differs") {
		t.Errorf("-more after editing the template: exit %d stderr %q, want a refusal naming the workdir", code, stderr)
	}
	if err := os.Remove(filepath.Join(expDir, "tpl", "AGENTS.md")); err != nil {
		t.Fatal(err)
	}
	writeFile(t, exp, strings.Replace(readFile(t, exp), "1.27.4", "1.27.5", 1))
	if code, stderr := run("-more"); code != cli.ExitError || !strings.Contains(stderr, "its prompt, variants or evaluators differ") {
		t.Errorf("-more after editing an evaluator: exit %d stderr %q, want a refusal naming the spec", code, stderr)
	}
}

func TestRunVsRefusesAChangedSpec(t *testing.T) {
	bin, _, _ := fakeHarness(t, "cat "+ompRead)
	exp := twoCaseExperiment(t)
	ref := t.TempDir()
	var stdout, stderr bytes.Buffer
	if code := cli.Run([]string{"run", "-harness", "omp", "-bin", bin, "-out", ref, "-n", "3", exp}, &stdout, &stderr); code != cli.ExitOK {
		t.Fatalf("reference run: exit %d, stderr %q", code, stderr.String())
	}
	writeFile(t, exp, strings.Replace(readFile(t, exp), "noisy question", "an easier question", 1))
	stderr.Reset()
	code := cli.Run([]string{"run", "-harness", "omp", "-bin", bin, "-out", t.TempDir(), "-budget", "10", "-vs", ref, exp}, &stdout, &stderr)
	if code != cli.ExitError || !strings.Contains(stderr.String(), `case "noisy" has different prompts or evaluators`) {
		t.Errorf("-vs against a run with another prompt: exit %d stderr %q", code, stderr.String())
	}
}

func TestRunRotatesPromptVariants(t *testing.T) {
	bin, argsFile, _ := fakeHarness(t, "cat "+ompRead)
	path := filepath.Join(t.TempDir(), "exp.json")
	writeFile(t, path, `{"schema":"flare.experiment/v1","name":"e","cases":[
		{"id":"c","prompt":"original wording","variants":["other wording"],"evaluators":[{"type":"contains","value":"1.27.4"}]}]}`)
	out := t.TempDir()
	var stdout, stderr bytes.Buffer
	if code := cli.Run([]string{"run", "-harness", "omp", "-bin", bin, "-out", out, "-n", "2", path}, &stdout, &stderr); code != cli.ExitOK {
		t.Fatalf("exit %d, stderr %q", code, stderr.String())
	}
	m := loadRunDir(t, out)
	if len(m.Cases) != 2 || m.Cases[0].Variant != 0 || m.Cases[1].Variant != 1 {
		t.Errorf("samples %+v, want variants 0 then 1", m.Cases)
	}
	if args := readFile(t, argsFile); !strings.Contains(args, "other wording") {
		t.Errorf("last sample's harness arguments %q, want the variant wording", args)
	}
	if m.Setup["c"].Spec == "" {
		t.Errorf("manifest setup %+v, want a spec fingerprint", m.Setup)
	}
	stdout.Reset()
	if code := cli.Run([]string{"run", "-harness", "omp", "-bin", bin, "-out", out, "-more", "-n", "1", path}, &stdout, &stderr); code != cli.ExitOK {
		t.Fatalf("-more: exit %d, stderr %q", code, stderr.String())
	}
	if m := loadRunDir(t, out); len(m.Cases) != 3 || m.Cases[2].Variant != 0 {
		t.Errorf("after -more: %+v, want the rotation to continue with the original prompt (sample 3)", m.Cases)
	}
}

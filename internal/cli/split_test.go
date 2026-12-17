package cli_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/RafaSG13/flare/internal/cli"
	"github.com/RafaSG13/flare/internal/experiment"
)

func TestSplitTagsAnExperiment(t *testing.T) {
	out := filepath.Join(t.TempDir(), "runs", "rt.json")
	var stdout, stderr bytes.Buffer
	code := cli.Run([]string{"split", "-seed", "1", "-out", out, "../../testdata/experiment/repo-tour.json"}, &stdout, &stderr)
	if code != cli.ExitOK || !strings.Contains(stdout.String(), "split: 4 train, 2 validation, 2 test (seed 1)") {
		t.Fatalf("exit %d stdout %q stderr %q", code, stdout.String(), stderr.String())
	}

	// The copy lives elsewhere: its workdirs must still resolve, and it must validate.
	stdout.Reset()
	if code := cli.Run([]string{"validate", out}, &stdout, &stderr); code != cli.ExitOK {
		t.Fatalf("validate: exit %d stderr %q", code, stderr.String())
	}
	f, err := os.Open(out)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	exp, err := experiment.Load(f)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range exp.Cases {
		roles := 0
		for _, tag := range c.Tags {
			switch tag {
			case "train", "validation", "test":
				roles++
			case "holdout":
				t.Errorf("case %s still has the holdout tag", c.ID)
			}
		}
		if roles != 1 {
			t.Errorf("case %s has tags %v, want exactly one of train, validation, test", c.ID, c.Tags)
		}
		if _, err := os.Stat(filepath.Join(filepath.Dir(out), c.Workdir)); err != nil {
			t.Errorf("case %s workdir %q does not resolve from the new file: %v", c.ID, c.Workdir, err)
		}
	}

	stderr.Reset()
	if code := cli.Run([]string{"split", "-out", out, "../../testdata/experiment/repo-tour.json"}, &stdout, &stderr); code != cli.ExitError || !strings.Contains(stderr.String(), "exists") {
		t.Errorf("existing -out: exit %d stderr %q, want a refusal", code, stderr.String())
	}
	if code := cli.Run([]string{"split", "../../testdata/experiment/repo-tour.json"}, &stdout, &stderr); code != cli.ExitError {
		t.Errorf("no -out: exit %d, want 2", code)
	}
}

func TestSplitKeepsOtherTagsAndFields(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "exp.json")
	writeFile(t, src, `{"schema":"flare.experiment/v1","name":"e","evaluators":[{"type":"no_tool_errors"}],"cases":[
		{"id":"a","prompt":"p <b> & q","tags":["slow","holdout"]},{"id":"b","prompt":"p"},{"id":"c","prompt":"p"},{"id":"d","prompt":"p"}]}`)
	out := filepath.Join(dir, "out.json")
	var stdout, stderr bytes.Buffer
	if code := cli.Run([]string{"split", "-out", out, src}, &stdout, &stderr); code != cli.ExitOK {
		t.Fatalf("exit %d stderr %q", code, stderr.String())
	}
	var doc struct {
		Cases []struct {
			ID     string   `json:"id"`
			Prompt string   `json:"prompt"`
			Tags   []string `json:"tags"`
		} `json:"cases"`
	}
	if err := json.Unmarshal([]byte(readFile(t, out)), &doc); err != nil {
		t.Fatal(err)
	}
	a := doc.Cases[0]
	if a.Prompt != "p <b> & q" || len(a.Tags) < 1 || a.Tags[0] != "slow" || len(a.Tags) != 2 {
		t.Errorf("case a %+v, want prompt untouched and tags [slow, <role>]", a)
	}
	if strings.Contains(readFile(t, out), `\u003c`) {
		t.Errorf("output escapes HTML characters:\n%s", readFile(t, out))
	}
}

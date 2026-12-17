package cli

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/RafaSG13/flare/internal/experiment"
	"github.com/RafaSG13/flare/internal/runlog"
)

// caseSetups fingerprints what each of cases is run with: its scored spec and
// its workdir template (resolved against expDir). Templates are hashed once.
func caseSetups(cases []experiment.Case, expDir string) (map[string]runlog.CaseSetup, error) {
	hashes := map[string]string{}
	out := make(map[string]runlog.CaseSetup, len(cases))
	for _, c := range cases {
		s := runlog.CaseSetup{Spec: c.Fingerprint}
		if dir := templateDir(expDir, c.Workdir); dir != "" {
			h, ok := hashes[dir]
			if !ok {
				var err error
				if h, err = hashDir(dir); err != nil {
					return nil, err
				}
				hashes[dir] = h
			}
			s.Workdir = h
		}
		out[c.ID] = s
	}
	return out, nil
}

// hashDir fingerprints a workdir template: the relative path, size and
// content of its regular files and the target of its symlinks, in lexical
// order. Directories and other file types are ignored, as task.copyDir does.
func hashDir(dir string) (string, error) {
	h := sha256.New()
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		switch {
		case d.Type()&fs.ModeSymlink != 0:
			target, err := os.Readlink(path)
			if err != nil {
				return err
			}
			fmt.Fprintf(h, "l %s %s\n", rel, target)
		case d.Type().IsRegular():
			info, err := d.Info()
			if err != nil {
				return err
			}
			fmt.Fprintf(h, "f %s %d\n", rel, info.Size())
			f, err := os.Open(path)
			if err != nil {
				return err
			}
			_, err = io.Copy(h, f)
			f.Close()
			return err
		}
		return nil
	})
	if err != nil {
		return "", fmt.Errorf("fingerprint %s: %w", dir, err)
	}
	return hex.EncodeToString(h.Sum(nil))[:16], nil
}

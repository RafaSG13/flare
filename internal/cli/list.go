package cli

import (
	"cmp"
	"flag"
	"fmt"
	"io"
	"slices"
	"time"

	"github.com/RafaSG13/flare/internal/store"
)

// runList implements `flare list`: it prints the stored run IDs ordered by
// Meta.Date, breaking ties by ID.
func runList(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("list", flag.ContinueOnError)
	fs.SetOutput(stderr)

	if err := fs.Parse(args); err != nil {
		return ExitError
	}

	disk := store.NewDisk(".")
	ids, err := disk.List()
	if err != nil {
		fmt.Fprintln(stderr, "flare list:", err)
		return ExitError
	}

	// List only returns IDs, so each run is read to get its date.
	type entry struct {
		id   string
		date time.Time
	}
	entries := make([]entry, 0, len(ids))
	for _, id := range ids {
		run, err := disk.Get(id)
		if err != nil {
			fmt.Fprintln(stderr, "flare list:", err)
			return ExitError
		}
		entries = append(entries, entry{id: id, date: run.Meta.Date})
	}

	slices.SortFunc(entries, func(a, b entry) int {
		if c := a.date.Compare(b.date); c != 0 {
			return c
		}
		return cmp.Compare(a.id, b.id)
	})

	for _, e := range entries {
		fmt.Fprintln(stdout, e.id)
	}
	return ExitOK
}

package cli

import (
	"flag"
	"fmt"
	"io"

	"github.com/RafaSG13/flare/internal/config"
	"github.com/RafaSG13/flare/internal/store"
	"github.com/RafaSG13/flare/internal/tui"
	"github.com/RafaSG13/flare/internal/tui/theme"
)

// runTUI implements `flare tui`. Settings come from .flare/config.json and
// the flags override them for this session only.
func runTUI(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("tui", flag.ContinueOnError)
	fs.SetOutput(stderr)
	themeName := fs.String("theme", "", "color theme (overrides the config)")
	chart := fs.String("chart", "", "chart shown first (overrides the config)")
	if err := fs.Parse(args); err != nil {
		return ExitError
	}

	cfg, err := config.Load(".")
	if err != nil {
		fmt.Fprintln(stderr, "flare tui:", err)
		return ExitError
	}
	if *themeName != "" {
		cfg.Theme = *themeName
	}
	if *chart != "" {
		cfg.DefaultChart = *chart
	}

	th, ok := theme.ByName(cfg.Theme)
	if !ok {
		fmt.Fprintf(stderr, "flare tui: unknown theme %q; available: %v\n", cfg.Theme, theme.Names())
		return ExitError
	}

	opts := tui.Options{
		Theme:        th,
		DefaultChart: cfg.DefaultChart,
		Metric:       cfg.Metric,
		Threshold:    cfg.Threshold,
		Save: func(s tui.Settings) error {
			// Reload so only the saved fields change and any other edit
			// made to the file while the TUI was open is kept.
			saved, err := config.Load(".")
			if err != nil {
				return err
			}
			saved.Theme, saved.DefaultChart, saved.Metric = s.Theme, s.Chart, s.Metric
			return config.Save(".", saved)
		},
	}

	if err := tui.Run(store.NewDisk("."), opts); err != nil {
		fmt.Fprintf(stderr, "flare: error running TUI: %v\n", err)
		return ExitError
	}
	return ExitOK
}

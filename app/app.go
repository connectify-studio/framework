// Package app wires a connector together: it builds the Cobra root command for
// cs-{name}, resolves local storage, opens the logger/credential/state stores,
// registers the shared --json/--csv/--verbose flags and the `config` command,
// and exposes everything to connector commands via the command context.
package app

import (
	"context"
	"fmt"
	"os"

	"github.com/spf13/cobra"
	"golang.org/x/term"

	"github.com/connectify-studio/framework/creds"
	"github.com/connectify-studio/framework/logx"
	"github.com/connectify-studio/framework/paths"
	"github.com/connectify-studio/framework/render"
	"github.com/connectify-studio/framework/state"
)

// Config describes a connector to App.New.
type Config struct {
	// Name is the bare connector name, e.g. "namecheap" (binary cs-namecheap).
	Name string
	// Short is the one-line description shown in help.
	Short string
	// CredSpec declares the credentials the connector uses.
	CredSpec creds.Spec
}

// App is the runtime context shared by all of a connector's commands.
type App struct {
	Name  string
	Paths paths.Paths
	Creds *creds.Store
	State *state.Store
	Log   *logx.Logger
	Root  *cobra.Command

	flagJSON    bool
	flagCSV     bool
	flagVerbose bool
}

type ctxKey struct{}

// New builds an App and its Cobra root command. Stores and the logger are opened
// lazily in the root command's PersistentPreRunE, after flags are parsed.
func New(cfg Config) (*App, error) {
	p, err := paths.For(cfg.Name)
	if err != nil {
		return nil, err
	}
	a := &App{Name: cfg.Name, Paths: p}

	root := &cobra.Command{
		Use:           "cs-" + cfg.Name,
		Short:         cfg.Short,
		SilenceUsage:  true,
		SilenceErrors: true,
		PersistentPreRunE: func(cmd *cobra.Command, _ []string) error {
			return a.setup(cmd, cfg)
		},
	}
	root.PersistentFlags().BoolVar(&a.flagJSON, "json", false, "output JSON")
	root.PersistentFlags().BoolVar(&a.flagCSV, "csv", false, "output CSV")
	root.PersistentFlags().BoolVarP(&a.flagVerbose, "verbose", "v", false, "log to stderr")
	root.MarkFlagsMutuallyExclusive("json", "csv")

	root.AddCommand(configCommand(a))
	a.Root = root
	return a, nil
}

// setup ensures directories and opens the logger and stores, then injects the
// App into the command context for child commands to retrieve.
func (a *App) setup(cmd *cobra.Command, cfg Config) error {
	if err := a.Paths.EnsureDirs(); err != nil {
		return err
	}
	log, err := logx.Open(a.Paths.Logs, a.Name, a.flagVerbose)
	if err != nil {
		return err
	}
	a.Log = log
	if a.Creds, err = creds.Open(a.Name, a.Paths.Credentials, cfg.CredSpec); err != nil {
		return err
	}
	if a.State, err = state.Open(a.Paths.State); err != nil {
		return err
	}
	cmd.SetContext(context.WithValue(cmd.Context(), ctxKey{}, a))
	return nil
}

// FromContext retrieves the App injected by the root command. Connector command
// RunE handlers call this to reach creds, state, logging, and output settings.
func FromContext(ctx context.Context) *App {
	a, _ := ctx.Value(ctxKey{}).(*App)
	return a
}

// Format returns the output format selected by --json/--csv, defaulting to a
// text table.
func (a *App) Format() render.Format {
	switch {
	case a.flagJSON:
		return render.JSON
	case a.flagCSV:
		return render.CSV
	default:
		return render.Table
	}
}

// Render writes a result to stdout using the selected format.
func (a *App) Render(r render.Result) error {
	return render.Write(os.Stdout, r, a.Format())
}

// Execute runs the root command and returns the process exit code.
func (a *App) Execute() int {
	err := a.Root.Execute()
	if a.Log != nil {
		a.Log.Close()
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}
	return 0
}

// StdoutIsTTY reports whether stdout is an interactive terminal. Useful for
// connectors that want to vary behaviour when piped.
func StdoutIsTTY() bool {
	return term.IsTerminal(int(os.Stdout.Fd()))
}

// configCommand provides `config set/get/list` for managing credentials without
// the interactive prompt.
func configCommand(a *App) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "config",
		Short: "Manage stored credentials",
	}
	cmd.AddCommand(&cobra.Command{
		Use:   "set <key> <value>",
		Short: "Store a credential value",
		Args:  cobra.ExactArgs(2),
		RunE: func(_ *cobra.Command, args []string) error {
			return a.Creds.Set(args[0], args[1])
		},
	})
	cmd.AddCommand(&cobra.Command{
		Use:   "get <key>",
		Short: "Print a credential value",
		Args:  cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			v, ok := a.Creds.Get(args[0])
			if !ok {
				return fmt.Errorf("no value for %q", args[0])
			}
			fmt.Println(v)
			return nil
		},
	})
	cmd.AddCommand(&cobra.Command{
		Use:   "list",
		Short: "List stored credentials (secrets masked)",
		Args:  cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			res := render.Result{Columns: []string{"key", "value"}}
			for k, v := range a.Creds.List() {
				res.Rows = append(res.Rows, []string{k, v})
			}
			return a.Render(res)
		},
	})
	return cmd
}

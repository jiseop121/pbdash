package cli

import (
	"context"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/jiseop121/pbdash/internal/apperr"
	"github.com/jiseop121/pbdash/internal/config"
	"github.com/jiseop121/pbdash/internal/output"
	"github.com/jiseop121/pbdash/internal/pocketbase"
)

type DispatcherConfig struct {
	Context                 context.Context
	Stdin                   io.Reader
	Stdout, Stderr          io.Writer
	Version, DataDir        string
	Machine, Script, Direct bool
}

type commandContext = config.Context

type Dispatcher struct {
	stdin                                    io.Reader
	stdout, stderr                           io.Writer
	version                                  string
	store                                    *config.Store
	dbStore                                  *config.DBStore
	suStore                                  *config.SuperuserStore
	ctxStore                                 *config.ContextStore
	pbClient                                 *pocketbase.Client
	saveSavedContext                         func(config.Context) error
	clearSavedContext                        func() error
	sessionCtx, savedCtx                     commandContext
	hasSaved, isREPL, isTTY, machine, script bool
	navigatorRunner                          func(context.Context, navigatorRoute) error
	startupErrs                              []error
}

func NewDispatcher(cfg DispatcherConfig) *Dispatcher {
	d := &Dispatcher{
		stdin: cfg.Stdin, stdout: cfg.Stdout, stderr: cfg.Stderr, version: cfg.Version,
		machine: cfg.Machine, script: cfg.Script,
		store:   config.NewStore(cfg.DataDir),
		dbStore: config.NewDBStore(cfg.DataDir), suStore: config.NewSuperuserStore(cfg.DataDir),
		ctxStore: config.NewContextStore(cfg.DataDir), pbClient: pocketbase.NewClient(),
	}
	d.navigatorRunner = d.runNavigatorTUI
	ctx := cfg.Context
	if ctx == nil {
		ctx = context.Background()
	}
	// Legacy modes report a damaged default even for help/version. Machine
	// commands load it with their own snapshot, after argument validation.
	if !d.machine && !cfg.Direct {
		err := d.store.View(ctx, func(tx *config.Tx) error {
			saved, ok, err := tx.Context.Load()
			d.savedCtx, d.hasSaved = saved, ok
			if err != nil {
				d.startupErrs = append(d.startupErrs, apperr.RuntimeErr(defaultWarning, fmt.Sprintf("Fix or remove %q, then retry.", filepath.Join(cfg.DataDir, "context.json")), err))
			}
			return nil
		})
		if err != nil {
			d.startupErrs = append(d.startupErrs, mapStoreError(err))
		}
	}
	return d
}
func (d *Dispatcher) StartupErrors() []error { return d.startupErrs }
func (d *Dispatcher) SetTerminal(v bool)     { d.isTTY = v }
func (d *Dispatcher) SetREPLRuntime(v bool)  { d.isREPL = v }
func (d *Dispatcher) HasTTY() bool           { return d.isTTY }
func (d *Dispatcher) IsInteractiveTTY() bool { return d.isREPL && d.isTTY }
func (d *Dispatcher) RunNavigator(ctx context.Context) error {
	return d.navigatorRunner(ctx, navigatorRoute{})
}

func (d *Dispatcher) Execute(ctx context.Context, line string) error {
	return d.print(d.RunLine(ctx, line))
}
func (d *Dispatcher) ExecuteArgs(ctx context.Context, args []string) error {
	return d.print(d.RunArgs(ctx, args))
}
func (d *Dispatcher) print(result output.Result, err error) error {
	if err == nil && result.Text != "" {
		if _, err = fmt.Fprintln(d.stdout, result.Text); err != nil {
			return apperr.RuntimeErr("Could not write command output.", "", err)
		}
	}
	return err
}
func (d *Dispatcher) RunLine(ctx context.Context, line string) (output.Result, error) {
	args, err := ParseCommandLine(line)
	if err != nil {
		return output.Result{}, apperr.Invalid("Could not parse command line.", "Check quotes and escape characters.")
	}
	if len(args) > 0 && args[0] == "pbdash" {
		args = args[1:]
	}
	if len(args) == 0 && !d.machine {
		return output.Result{}, nil
	}
	return d.run(ctx, args, false)
}
func (d *Dispatcher) RunArgs(ctx context.Context, args []string) (output.Result, error) {
	return d.run(ctx, args, true)
}

func (d *Dispatcher) run(ctx context.Context, args []string, direct bool) (output.Result, error) {
	if len(args) == 0 {
		return output.Result{}, unexpected()
	}
	if args[0] == "ui" {
		return output.Result{}, apperr.Invalid("Web UI is under development.", "")
	}
	key := commandKey(args)
	for _, c := range commands {
		if c.Path != key || args[0] != strings.SplitN(c.Path, " ", 2)[0] {
			continue
		}
		if (d.machine && d.script && !c.Batch) || direct && !c.Direct {
			return output.Result{}, unexpected()
		}
		o, err := parseOptions(c, args[len(strings.Fields(c.Path)):], d.machine && d.script)
		if err != nil {
			return output.Result{}, err
		}
		switch key {
		case "exit", "quit":
			return output.Result{}, ErrExitRequested
		case "help", "version":
			result := output.Result{Text: d.version, Data: map[string]string{"version": d.version}}
			if key == "help" {
				if d.machine {
					result.Data = map[string]any{"commands": commands}
				} else {
					result.Text = helpText()
				}
			}
			if d.machine {
				err := d.store.View(ctx, func(tx *config.Tx) error {
					if _, _, err := tx.Context.Load(); err != nil {
						result.Warnings = []string{defaultWarning}
					}
					return nil
				})
				if err != nil {
					return output.Result{}, mapStoreError(err)
				}
			}
			return result, nil
		}
		if args[0] == "api" {
			return d.api(ctx, c, o, direct)
		}
		return d.local(ctx, c, o, direct)
	}
	if d.machine {
		return output.Result{}, unexpected()
	}
	return output.Result{}, apperr.Invalid("Unknown command `"+args[0]+"`.", "Run `help` to see available commands.")
}

const defaultWarning = "Could not load saved default context."

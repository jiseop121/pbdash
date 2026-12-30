package cli

import (
	"flag"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"

	"github.com/jiseop121/pbdash/internal/apperr"
)

// A condition is a conjunction. Any matching condition makes the option
// required. State names denote preconditions that depend on local settings.
type condition struct {
	Option  string   `json:"option,omitempty"`
	Values  []string `json:"values,omitempty"`
	Present string   `json:"present,omitempty"`
	Absent  string   `json:"absent,omitempty"`
	State   string   `json:"state,omitempty"`
}

type option struct {
	Name         string         `json:"name"`
	Type         string         `json:"type"`
	Required     bool           `json:"required"`
	Default      any            `json:"default"`
	Defaults     map[string]any `json:"defaults,omitempty"`
	Values       []string       `json:"values,omitempty"`
	Conflicts    []string       `json:"conflicts,omitempty"`
	RequiredWhen []condition    `json:"requiredWhen,omitempty"`
	Repeatable   bool           `json:"repeatable"`
	Batch        bool           `json:"batch"`
	label        string
}

type command struct {
	Path          string   `json:"path"`
	Description   string   `json:"description"`
	Options       []option `json:"options"`
	Result        string   `json:"result"`
	LocalMutation bool     `json:"localMutation"`
	Direct        bool     `json:"direct"`
	Batch         bool     `json:"batch"`
	RequiredOneOf []string `json:"requiredOneOf,omitempty"`
}

func opt(name, label string, required bool) option {
	return option{Name: "--" + name, label: label, Required: required, Type: "string", Batch: true}
}
func toggle(name string) option {
	o := opt(name, "", false)
	o.Type = "boolean"
	o.Default = false
	return o
}
func page(name string) option {
	o := opt(name, "n", false)
	o.Type = "positiveInteger"
	return o
}

func catalog(machine bool) []command {
	db := opt("db", "dbAlias", true)
	alias := opt("alias", "dbAlias", true)
	account := opt("alias", "superuserAlias", true)
	su := opt("superuser", "superuserAlias", false)
	root := su
	root.Default = "root"
	email := opt("email", "email", true)
	url := opt("url", "baseUrl", true)
	password := opt("password", "password", false)
	password.Conflicts = []string{"--password-stdin"}
	password.Batch = false
	stdin := toggle("password-stdin")
	stdin.Batch = false
	requiredStdin := stdin
	requiredStdin.Required = machine
	addStdin := stdin
	addStdin.RequiredWhen = []condition{{Absent: "--password"}}
	addStdin.Conflicts = []string{"--password"}
	collection := opt("collection", "collectionName", true)
	view := opt("view", "auto|tui|table", false)
	view.Default = "auto"
	view.Values = []string{"auto", "tui", "table"}

	format := opt("format", "table|csv|markdown", false)
	format.Default = "table"
	format.Values = []string{"table", "csv", "markdown"}
	format.Defaults = map[string]any{"text": "table", "json": nil, "jsonl": nil}
	format.RequiredWhen = []condition{{Present: "--out"}}
	if machine {
		// Omission selects the JSON response. Only exports accept a format.
		format.Default = nil
		format.Values = []string{"csv", "markdown"}
		view.Values = []string{"auto", "table"}
	}
	out := opt("out", "path", false)
	out.RequiredWhen = []condition{{Option: "--format", Values: []string{"csv", "markdown"}}}
	fields := opt("fields", "field,...", false)
	var commands []command
	add := func(path, desc, kind string, options ...option) {
		if options == nil {
			options = []option{}
		}
		c := command{Path: path, Description: desc, Options: options, Result: kind, Direct: true, Batch: true, LocalMutation: kind == "change"}
		switch path {
		case "setup", "superuser add":
			c.Batch = false
		case "db update":
			c.RequiredOneOf = []string{"--new-alias", "--url"}
		case "superuser update":
			c.RequiredOneOf = []string{"--new-alias", "--email", "--password-stdin"}
		case "exit", "quit":
			c.Direct = false
		}
		commands = append(commands, c)
	}
	add("version", "Print CLI version.", "object")
	add("help", "Show available commands.", "object")
	add("setup", "Register a database and account. Use --password-stdin in automation.", "change", db, url, email, root, requiredStdin, toggle("default"))
	add("db add", "Save a PocketBase base URL as a db alias.", "change", alias, url)
	add("db list", "List saved db aliases.", "list")
	reuse := toggle("reuse-credentials")
	reuse.RequiredWhen = []condition{{Present: "--url", State: "server_change_with_accounts"}}
	add("db update", "Rename a database or change its server.", "change", alias, opt("new-alias", "dbAlias", false), opt("url", "baseUrl", false), reuse)
	add("db remove", "Remove a saved db alias.", "change", alias)
	add("superuser add", "Save superuser credentials for a db alias.", "change", db, account, email, password, addStdin)
	add("superuser list", "List superuser aliases for a db alias.", "list", db)
	add("superuser update", "Change only the supplied account settings.", "change", db, account, opt("new-alias", "superuserAlias", false), opt("email", "email", false), stdin)
	add("superuser remove", "Remove a saved superuser alias.", "change", db, account)
	add("context show", "Show current session/saved target context.", "list")
	add("context use", "Set active session target context.", "session", db, su)
	optionalDB := db
	optionalDB.Required = false
	saveDB := optionalDB
	saveDB.RequiredWhen = []condition{{Present: "--superuser"}, {State: "no_session"}}
	add("context save", "Save the session or explicit target as default.", "change", saveDB, su)
	add("context clear", "Clear current session context.", "session")
	add("context unsave", "Remove saved default context.", "change")
	optionalDB.RequiredWhen = []condition{{State: "no_default_database"}}
	su.RequiredWhen = []condition{{State: "no_default_account_for_database"}}
	api := func(path, desc, kind string, options ...option) {
		args := append([]option{optionalDB, su}, options...)
		add("api "+path, desc, kind, append(args, format, out)...)
	}
	api("collections", "List collections from PocketBase.", "list", page("page"), page("per-page"))
	api("collection", "Get one collection by name.", "object", opt("name", "collectionName", true))
	api("records", "List records with paging, sort, and filter options.", "list", collection, page("page"), page("per-page"), opt("sort", "expr", false), opt("filter", "expr", false), fields, view)
	api("record", "Get one record by id.", "object", collection, opt("id", "recordId", true), fields)
	add("exit", "End the session or script.", "exit")
	add("quit", "End the session or script.", "exit")
	return commands
}

var commands = catalog(false)

func DirectCommand(head string) bool {
	for _, c := range commands {
		if c.Direct && strings.SplitN(c.Path, " ", 2)[0] == head {
			return true
		}
	}
	return false
}

func helpText() string {
	var b strings.Builder
	b.WriteString(`pbdash command reference

Run modes:
  pbdash                         Start full-screen TUI mode.
  pbdash -repl                   Start legacy REPL mode.
  pbdash -c "<command>"          Run one command and exit.
  pbdash <script-file>           Execute commands from a script file.
  pbdash [--json] <command>      Run a direct command.
  pbdash --jsonl <script-file>   Emit one JSON object per command until failure.
  pbdash -ui                     Reserved for the future web UI (currently under development).

Core commands:
`)
	for _, c := range commands {
		switch c.Path {
		case "db add":
			b.WriteString("\nDB commands:\n")
		case "superuser add":
			b.WriteString("\nSuperuser commands:\n")
		case "context show":
			b.WriteString("\nContext commands:\n")
		case "api collections":
			b.WriteString("\nAPI commands (read-only GET):\n")
		case "exit":
			b.WriteString("\nSession commands:\n")
		}
		usage := c.Path
		for _, o := range c.Options {
			s := o.Name
			if o.label != "" {
				s += " <" + o.label + ">"
			}
			if !o.Required && o.Name != "--password" && !(strings.HasPrefix(c.Path, "api ") && (o.Name == "--db" || o.Name == "--superuser")) && !(c.Path == "superuser add" && o.Name == "--password-stdin") {
				s = "[" + s + "]"
			}
			if o.Name == "--password-stdin" && c.Path == "superuser add" {
				s = "| " + s
			}
			usage += " " + s
		}
		if len(usage) >= 32 {
			usage += "\n  " + strings.Repeat(" ", 32)
		}
		fmt.Fprintf(&b, "  %-32s%s\n", usage, c.Description)
	}
	b.WriteString("\nOutput:\n  Default format is table.\n  csv/markdown requires --out <path>.\n  TUI view requires a TTY terminal.")
	return b.String()
}

type options map[string]string

func (o options) has(name string) bool { _, ok := o[name]; return ok }

func parseOptions(c command, args []string, batch, legacy bool) (options, error) {
	fs := flag.NewFlagSet(c.Path, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	values := options{}
	var optionErr error
	for _, o := range c.Options {
		key := o.Name[2:]
		record := func(value string) error {
			if values.has(key) {
				optionErr = apperr.Invalid("Duplicate option "+o.Name+".", "").WithCode("duplicate_option")
				return optionErr
			}
			if batch && !o.Batch || (o.Type == "boolean" && value != "true") {
				optionErr = apperr.Invalid("Unsupported option for this mode.", "")
				return optionErr
			}
			// A legacy string value may begin with --. A declared flag still
			// signals a missing value unless supplied via --name=value.
			raw := args[len(args)-len(fs.Args())-1]
			name, _, _ := strings.Cut(strings.TrimLeft(value, "-"), "=")
			known := fs.Lookup(name) != nil
			double := strings.HasPrefix(value, "--")
			flagValue := double && (!legacy || known || value == "--") || (!double && key != "sort" && strings.HasPrefix(value, "-") && known)
			if flagValue && raw == value {
				optionErr = unexpected()
				return optionErr
			}
			if key != "fields" && strings.TrimSpace(value) == "" && key != "sort" && key != "filter" {
				optionErr = apperr.Invalid("Empty option "+o.Name+".", "")
				return optionErr
			}
			if o.Type == "positiveInteger" {
				n, err := strconv.Atoi(value)
				if err != nil || n < 1 {
					optionErr = apperr.Invalid(o.Name+" must be a positive integer.", "")
					return optionErr
				}
			}
			if len(o.Values) > 0 {
				value = strings.ToLower(strings.TrimSpace(value))
				if !slices.Contains(o.Values, value) {
					optionErr = apperr.Invalid("Invalid "+o.Name+".", "Use "+strings.Join(o.Values, ", ")+".")
					return optionErr
				}
			}
			values[key] = value
			return nil
		}
		if o.Type == "boolean" {
			fs.BoolFunc(key, "", record)
		} else {
			fs.Func(key, "", record)
		}
	}
	err := fs.Parse(args)
	if optionErr != nil {
		return nil, optionErr
	}
	if err != nil || fs.NArg() > 0 {
		return nil, unexpected()
	}
	for _, o := range c.Options {
		if o.Required && !values.has(o.Name[2:]) {
			return nil, apperr.Invalid("Missing required option "+o.Name+".", "").WithCode("missing_option")
		}
	}
	if len(c.RequiredOneOf) > 0 && !slices.ContainsFunc(c.RequiredOneOf, func(name string) bool { return values.has(name[2:]) }) {
		return nil, apperr.Invalid("Supply at least one change.", "Use "+strings.Join(c.RequiredOneOf, ", ")+".")
	}
	return values, nil
}
func unexpected() error {
	return apperr.Invalid("Unexpected argument.", "Run pbdash help.").WithCode("unexpected_argument")
}

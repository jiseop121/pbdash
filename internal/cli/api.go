package cli

import (
	"context"
	"regexp"
	"strconv"
	"strings"

	"github.com/jiseop121/pbdash/internal/apperr"
	"github.com/jiseop121/pbdash/internal/config"
	"github.com/jiseop121/pbdash/internal/output"
	"github.com/jiseop121/pbdash/internal/pocketbase"
)

type pbSession struct {
	DB config.DB
	SU config.Superuser
}

var fieldName = regexp.MustCompile(`^[\pL\pN_]+$`)

func recordsState(o options) (RecordsQueryState, error) {
	state := RecordsQueryState{Collection: o["collection"], Sort: o["sort"], Filter: o["filter"]}
	state.Page, _ = strconv.Atoi(o["page"])
	state.PerPage, _ = strconv.Atoi(o["per-page"])
	if o.has("fields") {
		cols := strings.Split(o["fields"], ",")
		for _, col := range cols {
			if !fieldName.MatchString(strings.TrimSpace(col)) {
				return state, apperr.Invalid("Invalid field selection.", "Use comma-separated top-level names.").WithCode("invalid_fields")
			}
		}
		state.Fields = normalizeColumns(cols)
	}
	return state, nil
}

func (d *Dispatcher) api(ctx context.Context, c command, o options, direct bool) (output.Result, error) {
	var result output.Result
	state, err := recordsState(o)
	if err != nil {
		return result, err
	}
	format, err := output.ValidateOptions(o["format"], o["out"])
	if err != nil {
		return result, err
	}
	if path := o["out"]; path != "" && d.store.ReservedPath(path) {
		return result, apperr.Invalid("Cannot overwrite configuration files.", "Choose another output path.").WithCode("invalid_output")
	}
	view := o["view"]
	if view == "" {
		view = "auto"
	}
	if d.machine && (o["format"] == "table" || view == "tui") {
		return result, apperr.Invalid("Incompatible JSON output options.", "Omit --format table and --view tui.")
	}
	if (direct || d.machine) && view == "auto" {
		view = "table"
	}
	tui, err := shouldUseRecordsTUI(view, format, d.HasTTY())
	if err != nil {
		return result, err
	}

	target, session, warnings, err := d.target(ctx, o["db"], o["superuser"])
	if err != nil {
		return result, err
	}
	if tui && c.Path == "api records" {
		return result, d.runRecordsTUI(ctx, session, state)
	}
	result.Warnings = warnings
	var endpoint string
	switch c.Path {
	case "api collections":
		endpoint = pocketbase.BuildCollectionsEndpoint()
	case "api collection":
		endpoint = pocketbase.BuildCollectionEndpoint(o["name"])
	case "api records":
		endpoint = pocketbase.BuildRecordsEndpoint(state.Collection)
	case "api record":
		endpoint = pocketbase.BuildRecordEndpoint(state.Collection, o["id"])
	}
	single := c.Result == "object"
	page, err := d.pbClient.Query(ctx, target, endpoint, state.QueryParams(), single)
	if err != nil {
		return result, mapPBError(err)
	}
	if d.machine && format == "table" {
		result.Data = page.Rows
		if single {
			if len(page.Rows) != 1 {
				return result, apperr.ExternalErr("Expected a single object.", "", nil).WithCode("invalid_response")
			}
			result.Data = page.Rows[0]
		}
		result.Meta = page.Meta
		return result, nil
	}
	result.Text, err = output.Render(format, o["out"], page)
	if d.machine {
		result.Data = map[string]any{"format": format, "path": o["out"], "rows": len(page.Rows)}
	}
	return result, err
}

// Select a consistent target, then release the lock before login, GET or retry.
func (d *Dispatcher) target(ctx context.Context, db, account string) (pocketbase.Target, pbSession, []string, error) {
	var target pocketbase.Target
	var session pbSession
	var warnings []string
	err := d.store.View(ctx, func(tx *config.Tx) error {
		saved, _, loadErr := tx.Context.Load()
		explicit := config.Context{DBAlias: db, SuperuserAlias: account}
		selected := config.Resolve(explicit, d.sessionCtx, saved)
		if loadErr != nil {
			if selected.DBAlias == "" || selected.SuperuserAlias == "" {
				return loadErr
			}
			warnings = []string{defaultWarning}
		}
		missing := apperr.Invalid("Select a database and account.", "Pass --db and --superuser.").WithCode("missing_target")
		if selected.DBAlias == "" || selected.SuperuserAlias == "" {
			return missing
		}
		item, found, err := tx.DB.Find(selected.DBAlias)
		if err != nil {
			return err
		}
		if !found {
			return missing
		}
		user, password, found, err := tx.Credential(item.Alias, selected.SuperuserAlias)
		if err != nil {
			return err
		}
		if !found {
			return missing
		}
		target = pocketbase.Target{DBAlias: item.Alias, SuperuserAlias: user.Alias, BaseURL: item.BaseURL, Email: user.Email, Revision: user.PasswordEnc,
			Password: func() (string, error) { plain, err := password(); return plain, mapStoreError(err) }}
		user.PasswordEnc = ""
		session = pbSession{DB: item, SU: user}
		return nil
	})
	return target, session, warnings, mapStoreError(err)
}

func (d *Dispatcher) fetchCollections(ctx context.Context, s pbSession) (pocketbase.QueryResult, error) {
	return d.fetch(ctx, s, pocketbase.BuildCollectionsEndpoint(), nil)
}
func (d *Dispatcher) fetchRecords(ctx context.Context, s pbSession, state RecordsQueryState) (pocketbase.QueryResult, error) {
	return d.fetch(ctx, s, pocketbase.BuildRecordsEndpoint(state.Collection), state.QueryParams())
}
func (d *Dispatcher) fetch(ctx context.Context, s pbSession, path string, params map[string]string) (pocketbase.QueryResult, error) {
	target, _, _, err := d.target(ctx, s.DB.Alias, s.SU.Alias)
	if err != nil {
		return pocketbase.QueryResult{}, err
	}
	page, err := d.pbClient.Query(ctx, target, path, params, false)
	return page, mapPBError(err)
}
func shouldUseRecordsTUI(view, format string, hasTTY bool) (bool, error) {
	if view == "tui" && format != "table" {
		return false, apperr.Invalid("`--view tui` requires `--format table`.", "Use `--format table` or switch view to `table`/`auto`.")
	}

	switch view {
	case "tui":
		if !hasTTY {
			return false, apperr.Invalid("`--view tui` requires a TTY terminal.", "Run `pbdash` in a terminal and execute this command there.")
		}
		return true, nil
	case "auto":
		return format == "table" && hasTTY, nil
	case "table":
		return false, nil
	default:
		return false, apperr.Invalid("Unsupported view mode.", "Use one of: auto, tui, table.")
	}
}

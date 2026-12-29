package cli

import (
	"context"
	"fmt"
	"net/url"
	"strings"

	"github.com/jiseop121/pbdash/internal/apperr"
	"github.com/jiseop121/pbdash/internal/config"
	"github.com/jiseop121/pbdash/internal/output"
)

func (d *Dispatcher) local(ctx context.Context, c command, o options, direct bool) (output.Result, error) {
	if err := d.prepare(c.Path, o, direct); err != nil {
		return output.Result{}, err
	}
	if c.Result == "list" {
		return d.list(ctx, c.Path, o, direct || d.machine)
	}
	change, err := d.change(ctx, c.Path, o)
	if err != nil {
		return output.Result{}, err
	}
	data := map[string]any{"changed": change.changed}
	if change.db.Alias != "" {
		data["db"] = change.db.Alias
	}
	if change.user.Alias != "" {
		data["superuser"] = change.user.Alias
	}
	return output.Result{Text: change.text, Data: data, Warnings: change.warnings}, nil
}

func (d *Dispatcher) list(ctx context.Context, path string, o options, redact bool) (output.Result, error) {
	var cols []string
	var rows []map[string]any
	var result output.Result
	err := d.store.View(ctx, func(tx *config.Tx) error {
		saved, ok, err := tx.Context.Load()
		if err != nil {
			if path == "context show" {
				return err
			}
			result.Warnings = []string{defaultWarning}
		}
		switch path {
		case "context show":
			cols = []string{"source", "db_alias", "superuser_alias"}
			rows = contextRows(d.sessionCtx, saved, ok)
		case "db list":
			dbs, err := tx.DB.List()
			if err != nil {
				return err
			}
			if redact {
				for i := range dbs {
					dbs[i].BaseURL = safeURL(dbs[i].BaseURL)
				}
			}
			cols = []string{"db_alias", "base_url"}
			rows = dbRows(dbs)
		case "superuser list":
			users, err := tx.SU.ListByDB(o["db"])
			if err != nil {
				return err
			}
			cols = []string{"db_alias", "superuser_alias", "email"}
			rows = superuserRows(users)
		}
		return nil
	})
	if err != nil {
		return output.Result{}, mapStoreError(err)
	}
	if d.machine {
		result.Data = rows
	} else if path == "context show" && len(rows) == 0 {
		result.Text = "No context configured."
	} else {
		result.Text = output.RenderTable(cols, rows)
	}
	return result, nil
}

func safeURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return ""
	}
	u.User = nil
	u.RawQuery = ""
	u.ForceQuery = false
	u.Fragment = ""
	u.RawFragment = ""
	return u.String()
}

type localChange struct {
	db       config.DB
	user     config.Superuser
	changed  bool
	text     string
	warnings []string
}

// Publish session changes and invalidate cached credentials only after every
// affected file has committed. No output or network access inside the callback.
func (d *Dispatcher) change(ctx context.Context, path string, o options) (localChange, error) {
	var old, saved config.Context
	session := d.sessionCtx
	var next string
	db, alias := o["db"], o["alias"]
	result := localChange{changed: true}
	run := d.store.Update
	if path == "context use" || path == "context clear" {
		run = d.store.View
	}
	err := run(ctx, func(tx *config.Tx) error {
		var loadErr error
		saved, _, loadErr = tx.Context.Load()
		if loadErr != nil {
			switch path {
			case "setup", "db update", "db remove", "superuser update", "superuser remove":
				return loadErr
			default:
				result.warnings = []string{defaultWarning}
			}
		}
		var err error
		switch path {
		case "setup":
			result.db = config.DB{Alias: db, BaseURL: o["url"]}
			result.user = config.Superuser{Alias: o["superuser"], Email: o["email"], Password: o["password"]}
			if result.user.Alias == "" {
				result.user.Alias = "root"
			}
			result.changed, err = tx.Setup(result.db, result.user, o.has("default"))
			result.user.Password = ""
			if err != nil {
				return err
			}
			if o.has("default") {
				saved, _, err = tx.Context.Load()
			}
			result.text = fmt.Sprintf("Configured db %q and superuser %q (changed=%t).", db, result.user.Alias, result.changed)
		case "db add":
			result.db = config.DB{Alias: alias, BaseURL: o["url"]}
			err = tx.DB.Add(alias, o["url"])
			result.text = fmt.Sprintf("Saved db alias %q.", alias)
		case "db update":
			result.db, err = tx.ChangeDB(alias, o["new-alias"], o["url"], o.has("reuse-credentials"))
			old.DBAlias, next = alias, result.db.Alias
			result.text = fmt.Sprintf("Updated db alias %q.", next)
		case "db remove":
			if err := tx.DB.Remove(alias); err != nil {
				return err
			}
			err = tx.SU.RemoveByDB(alias)
			old.DBAlias, result.db.Alias = alias, alias
			result.text = fmt.Sprintf("Removed db alias %q.", alias)
		case "superuser add", "superuser update", "superuser remove":
			result.db.Alias = db
			if path == "superuser add" {
				if _, err := tx.Select(db, ""); err != nil {
					return err
				}
				result.user, err = tx.SU.AddReturning(db, alias, o["email"], o["password"])
				result.text = fmt.Sprintf("Saved superuser alias %q for db %q.", alias, db)
			} else {
				old = config.Context{DBAlias: db, SuperuserAlias: alias}
				if path == "superuser update" {
					result.user, err = tx.ChangeAccount(db, alias, o["new-alias"], o["email"], o["password"])
					next = result.user.Alias
					result.text = fmt.Sprintf("Updated superuser alias %q for db %q.", next, db)
				} else {
					err = tx.SU.Remove(db, alias)
					result.user.Alias = alias
					result.text = fmt.Sprintf("Removed superuser alias %q from db %q.", alias, db)
				}
			}
		case "context use", "context save":
			su := o["superuser"]
			if db == "" {
				db, su = session.DBAlias, session.SuperuserAlias
			}
			if db == "" {
				return apperr.Invalid("No session context to save.", "Use context use first or pass --db.").WithCode("missing_target")
			}
			selected, err := tx.Select(db, su)
			if err != nil {
				return err
			}
			result.db.Alias, result.user.Alias = selected.DBAlias, selected.SuperuserAlias
			if path == "context use" {
				session = selected
				result.text = formatContextMessage("Updated session context", session)
			} else {
				saved = selected
				result.text = formatContextMessage("Saved default context", saved)
				return d.writeDefault(tx, saved)
			}
		case "context clear":
			session = config.Context{}
			result.text = "Cleared session context."
		case "context unsave":
			saved = config.Context{}
			result.text = "Removed saved default context."
			return d.writeDefault(tx, saved)
		default:
			return unexpected()
		}
		if err != nil || old.DBAlias == "" {
			return err
		}
		session = config.Retarget(session, old, next)
		updated := config.Retarget(saved, old, next)
		if updated.DBAlias == saved.DBAlias && updated.SuperuserAlias == saved.SuperuserAlias {
			return nil
		}
		saved = updated
		return d.writeDefault(tx, saved)
	})
	if err != nil {
		return localChange{}, mapStoreError(err)
	}
	d.sessionCtx, d.savedCtx, d.hasSaved = session, saved, saved.DBAlias != ""
	if old.DBAlias != "" {
		d.pbClient.Invalidate(old.DBAlias, old.SuperuserAlias)
	}
	return result, nil
}
func saveDefault(tx *config.Tx, selected config.Context) error {
	if selected.DBAlias == "" {
		return tx.Context.Clear()
	}
	return tx.Context.Save(selected)
}

func dbRows(items []config.DB) []map[string]any {
	rows := make([]map[string]any, 0, len(items))
	for _, item := range items {
		rows = append(rows, map[string]any{
			"db_alias": item.Alias,
			"base_url": item.BaseURL,
		})
	}
	return rows
}

func superuserRows(items []config.Superuser) []map[string]any {
	rows := make([]map[string]any, 0, len(items))
	for _, item := range items {
		rows = append(rows, map[string]any{
			"db_alias":        item.DBAlias,
			"superuser_alias": item.Alias,
			"email":           item.Email,
		})
	}
	return rows
}

func contextRows(sessionCtx, savedCtx commandContext, hasSaved bool) []map[string]any {
	rows := []map[string]any{}
	if strings.TrimSpace(sessionCtx.DBAlias) != "" || strings.TrimSpace(sessionCtx.SuperuserAlias) != "" {
		rows = append(rows, map[string]any{
			"source":          "session",
			"db_alias":        sessionCtx.DBAlias,
			"superuser_alias": sessionCtx.SuperuserAlias,
		})
	}
	if hasSaved {
		rows = append(rows, map[string]any{
			"source":          "saved",
			"db_alias":        savedCtx.DBAlias,
			"superuser_alias": savedCtx.SuperuserAlias,
		})
	}
	return rows
}

func formatContextMessage(prefix string, ctx commandContext) string {
	if strings.TrimSpace(ctx.SuperuserAlias) == "" {
		return fmt.Sprintf("%s: db=%q.", prefix, ctx.DBAlias)
	}
	return fmt.Sprintf("%s: db=%q superuser=%q.", prefix, ctx.DBAlias, ctx.SuperuserAlias)
}

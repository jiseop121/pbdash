package cli

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/jiseop121/pbdash/internal/apperr"
	"github.com/jiseop121/pbdash/internal/config"
	"golang.org/x/term"
)

// Local validation and any input must finish before taking a configuration lock.
func (d *Dispatcher) prepare(path string, o options, direct bool) error {
	if path == "db update" || path == "setup" || (path == "db add" && (direct || d.machine)) {
		if o.has("url") {
			if err := config.ValidateURL(o["url"]); err != nil {
				return mapStoreError(err)
			}
		}
	}
	if path == "context save" && o.has("superuser") && !o.has("db") {
		return apperr.Invalid("Supply --db with --superuser.", "")
	}
	if path != "setup" && path != "superuser add" && path != "superuser update" {
		return nil
	}
	if o.has("email") && (path != "superuser add" || direct || d.machine) {
		if err := config.ValidateEmail(o["email"]); err != nil {
			return mapStoreError(err)
		}
	}
	if o.has("password") && o.has("password-stdin") {
		return apperr.Invalid("Specify only one password source.", "").WithCode("duplicate_option")
	}
	if o.has("password") || path == "superuser update" && !o.has("password-stdin") {
		return nil
	}
	if d.script || d.isREPL {
		return apperr.Invalid("Cannot read passwords in a script or REPL.", "Run setup separately.")
	}
	var password string
	if o.has("password-stdin") {
		if d.stdin == nil {
			return apperr.Invalid("Password input required.", "")
		}
		line, err := bufio.NewReader(d.stdin).ReadString('\n')
		if err != nil && err != io.EOF {
			return apperr.RuntimeErr("Could not read password.", "", err)
		}
		password = strings.TrimSuffix(strings.TrimSuffix(line, "\n"), "\r")
	} else {
		f, ok := d.stdin.(*os.File)
		if d.machine || !d.isTTY || !ok || !term.IsTerminal(int(f.Fd())) {
			return apperr.Invalid("Password input required.", "Use --password-stdin.").WithCode("missing_password")
		}
		fmt.Fprint(d.stderr, "Password: ")
		secret, err := term.ReadPassword(int(f.Fd()))
		fmt.Fprintln(d.stderr)
		if err != nil {
			return apperr.RuntimeErr("Could not read password.", "", err)
		}
		password = string(secret)
	}
	if password == "" {
		return apperr.Invalid("Password cannot be empty.", "").WithCode("missing_password")
	}
	o["password"] = password
	return nil
}

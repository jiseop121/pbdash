package cli

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strings"

	"github.com/jiseop121/pbdash/internal/apperr"
	"github.com/jiseop121/pbdash/internal/config"
	"github.com/jiseop121/pbdash/internal/pocketbase"
)

func mapStoreError(err error) error {
	var app *apperr.Error
	var validation *config.ValidationError
	switch {
	case err == nil, errors.As(err, &app):
		return err
	case errors.Is(err, config.ErrBusy):
		return apperr.RuntimeErr("Configuration is busy.", "Retry after the current operation.", err).WithCode("config_busy").Temporary()
	case errors.Is(err, config.ErrRecoveryRequired):
		return apperr.RuntimeErr(err.Error(), "Restore matching configuration files from a trusted backup. Remove config.pending only after recovery.", err).WithCode("config_recovery_required")
	case errors.Is(err, config.ErrSetupConflict):
		return apperr.Invalid("Conflicting configuration.", "Use db update or superuser update.").WithCode("setup_conflict")
	case errors.As(err, &validation):
		return apperr.Invalid(validation.Message, "")
	default:
		return apperr.RuntimeErr("Local configuration storage failed.", "Check local file permissions and the configured key.", err).WithCode("config_failed")
	}
}

func mapPBError(err error) error {
	var app *apperr.Error
	var auth *pocketbase.AuthError
	var api *pocketbase.APIError
	var network net.Error
	switch {
	case err == nil, errors.As(err, &app):
		return err
	case errors.Is(err, context.DeadlineExceeded) || errors.As(err, &network) && network.Timeout():
		return apperr.ExternalErr("PocketBase request timed out.", "Retry later.", err).WithCode("timeout").Temporary()
	case errors.As(err, &auth):
		return apperr.ExternalErr("Authentication failed.", pbErrorHint(401, ""), err).WithCode("auth_failed")
	case errors.As(err, &api):
		e := apperr.ExternalErr(fmt.Sprintf("PocketBase API request failed with status %d.", api.Status), pbErrorHint(api.Status, api.Code), err)
		switch {
		case api.Status == 401:
			return e.WithCode("auth_failed")
		case api.Status == 403:
			return e.WithCode("forbidden")
		case api.Status == 404:
			return e.WithCode("not_found")
		case api.Status == 429:
			return e.WithCode("rate_limited").Temporary()
		case api.Status >= 500:
			return e.WithCode("server_unavailable").Temporary()
		default:
			return e.WithCode("request_failed")
		}
	case pocketbase.IsNetworkError(err):
		return apperr.ExternalErr("Network request to PocketBase failed.", "Check db URL and network connectivity.", err).WithCode("network_error")
	default:
		return apperr.ExternalErr("Invalid PocketBase response.", "Check server status.", err).WithCode("invalid_response")
	}
}
func pbErrorHint(status int, code string) string {
	switch status {
	case 400:
		switch code {
		case "invalid_filter":
			return "Filter syntax error. Example: name = 'foo' && active = true. See PocketBase filter docs."
		case "invalid_sort":
			return "Sort syntax error. Example: -created,+name (prefix + for asc, - for desc)."
		case "missing_required_fields":
			return "One or more required fields are missing from the request."
		default:
			if strings.Contains(code, "invalid_") {
				return "Request validation failed. Check filter/sort/page/per-page/fields options and retry."
			}
			if strings.Contains(code, "missing_") {
				return "A required request parameter is missing. Check --collection, --id, and other required flags."
			}
			return "Check request parameters and resource identifiers."
		}
	case 401:
		return "Authentication failed. Check superuser email and password for this db alias."
	case 403:
		return "The authenticated superuser lacks permission. Confirm the account has admin access."
	case 404:
		return "Resource not found. Check collection name, record id, and the db base URL."
	case 429:
		return "Rate limit exceeded. Wait a moment and retry, or reduce request frequency."
	case 500:
		return "PocketBase server error. Check server logs for details."
	default:
		return "Check PocketBase server logs and verify request parameters."
	}
}

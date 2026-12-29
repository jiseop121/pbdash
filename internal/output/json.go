package output

import (
	"encoding/json"
	"errors"
	"io"

	"github.com/jiseop121/pbdash/internal/apperr"
)

// WriteJSON uses the same envelope for one command and for each script line.
func WriteJSON(w io.Writer, line int, result Result, err error) error {
	response := struct {
		SchemaVersion int  `json:"schemaVersion"`
		Line          int  `json:"line,omitempty"`
		OK            bool `json:"ok"`
		*Result
		Error *apperr.Error `json:"error,omitempty"`
	}{SchemaVersion: 1, Line: line, OK: err == nil}
	if err == nil {
		response.Result = &result
	} else if !errors.As(err, &response.Error) {
		response.Error = apperr.RuntimeErr("Command failed.", "", err)
	}
	if err := json.NewEncoder(w).Encode(response); err != nil {
		return apperr.RuntimeErr("Could not write command output.", "Check the output stream.", err).WithCode("output_failed")
	}
	return nil
}

package output

import (
	"bufio"
	"encoding/csv"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// export stages rows beside the destination. A failed write or close leaves
// any existing export intact.
func export(path, format string, columns []string, rows []map[string]any) error {
	if len(columns) == 0 {
		columns = []string{"result"}
	}
	file, err := os.CreateTemp(filepath.Dir(path), ".pbdash-export-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	err = writeRows(file, format, columns, rows)
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(file.Name(), path)
}

func writeRows(w io.Writer, format string, columns []string, rows []map[string]any) error {
	buf := bufio.NewWriter(w)
	csvWriter := csv.NewWriter(buf)
	write := csvWriter.Write
	if format == "markdown" {
		write = func(cells []string) error {
			_, err := buf.WriteString("| " + strings.Join(cells, " | ") + " |\n")
			return err
		}
	}
	if err := write(columns); err != nil {
		return err
	}
	cells := make([]string, len(columns))
	if format == "markdown" {
		for i := range cells {
			cells[i] = "---"
		}
		if err := write(cells); err != nil {
			return err
		}
	}
	for _, row := range rows {
		for i, c := range columns {
			cells[i] = FormatValue(row[c])
			if format == "markdown" {
				cells[i] = strings.ReplaceAll(cells[i], "|", "\\|")
			}
		}
		if err := write(cells); err != nil {
			return err
		}
	}
	return buf.Flush()
}

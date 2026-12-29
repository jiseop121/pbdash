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
	dir, _ := filepath.Split(path)
	if dir == "" {
		dir = "."
	}
	file, err := os.CreateTemp(dir, ".pbdash-export-*")
	if err != nil {
		return err
	}

	err = writeRows(file, format, columns, rows)
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Rename(file.Name(), path)
	}
	if err != nil {
		_ = os.Remove(file.Name())
	}
	return err
}

func writeRows(w io.Writer, format string, columns []string, rows []map[string]any) error {
	var write func([]string) error
	var flush func() error
	if format == "csv" {
		out := csv.NewWriter(w)
		write = out.Write
		flush = func() error { out.Flush(); return out.Error() }
	} else {
		out := bufio.NewWriter(w)
		write = func(cells []string) error {
			for _, cell := range cells {
				// bufio retains the first error and reports it on the final write.
				out.WriteString("| ")
				out.WriteString(cell)
				out.WriteByte(' ')
			}
			_, err := out.WriteString("|\n")
			return err
		}
		flush = out.Flush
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
	return flush()
}

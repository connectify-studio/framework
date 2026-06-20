// Package render writes tabular results to an io.Writer as an aligned text
// table (default), JSON array, or CSV.
package render

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"text/tabwriter"
)

// Format selects the output encoding.
type Format string

const (
	Table Format = "table"
	JSON  Format = "json"
	CSV   Format = "csv"
)

// Result is a set of named columns and string rows. Each row must have the same
// length as Columns.
type Result struct {
	Columns []string
	Rows    [][]string
}

// Write encodes r to w in the given format. An empty or unknown format defaults
// to Table.
func Write(w io.Writer, r Result, format Format) error {
	switch format {
	case JSON:
		return writeJSON(w, r)
	case CSV:
		return writeCSV(w, r)
	case Table, "":
		return writeTable(w, r)
	default:
		return fmt.Errorf("unknown format %q", format)
	}
}

func writeTable(w io.Writer, r Result) error {
	tw := tabwriter.NewWriter(w, 0, 2, 2, ' ', 0)
	if len(r.Columns) > 0 {
		fmt.Fprintln(tw, strings.Join(r.Columns, "\t"))
	}
	for _, row := range r.Rows {
		fmt.Fprintln(tw, strings.Join(row, "\t"))
	}
	return tw.Flush()
}

func writeCSV(w io.Writer, r Result) error {
	cw := csv.NewWriter(w)
	if len(r.Columns) > 0 {
		if err := cw.Write(r.Columns); err != nil {
			return err
		}
	}
	for _, row := range r.Rows {
		if err := cw.Write(row); err != nil {
			return err
		}
	}
	cw.Flush()
	return cw.Error()
}

func writeJSON(w io.Writer, r Result) error {
	objects := make([]map[string]string, 0, len(r.Rows))
	for _, row := range r.Rows {
		obj := make(map[string]string, len(r.Columns))
		for i, col := range r.Columns {
			if i < len(row) {
				obj[col] = row[i]
			}
		}
		objects = append(objects, obj)
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(objects)
}

package render

import (
	"bytes"
	"strings"
	"testing"
)

func sample() Result {
	return Result{
		Columns: []string{"Name", "Expires"},
		Rows: [][]string{
			{"example.com", "2027-01-01"},
			{"foo.dev", "2026-09-09"},
		},
	}
}

func TestWriteCSV(t *testing.T) {
	var buf bytes.Buffer
	if err := Write(&buf, sample(), CSV); err != nil {
		t.Fatal(err)
	}
	got := buf.String()
	want := "Name,Expires\nexample.com,2027-01-01\nfoo.dev,2026-09-09\n"
	if got != want {
		t.Errorf("csv mismatch:\n got %q\nwant %q", got, want)
	}
}

func TestWriteJSON(t *testing.T) {
	var buf bytes.Buffer
	if err := Write(&buf, sample(), JSON); err != nil {
		t.Fatal(err)
	}
	got := buf.String()
	for _, want := range []string{`"Name": "example.com"`, `"Expires": "2026-09-09"`} {
		if !strings.Contains(got, want) {
			t.Errorf("json missing %q in:\n%s", want, got)
		}
	}
	if !strings.HasPrefix(strings.TrimSpace(got), "[") {
		t.Errorf("json should be an array, got:\n%s", got)
	}
}

func TestWriteTableDefault(t *testing.T) {
	var buf bytes.Buffer
	if err := Write(&buf, sample(), ""); err != nil {
		t.Fatal(err)
	}
	got := buf.String()
	if !strings.Contains(got, "Name") || !strings.Contains(got, "example.com") {
		t.Errorf("table missing content:\n%s", got)
	}
	// tabwriter pads the first column so the header and rows align.
	if !strings.Contains(got, "Name ") {
		t.Errorf("expected column padding in table output:\n%s", got)
	}
}

func TestWriteUnknownFormat(t *testing.T) {
	var buf bytes.Buffer
	if err := Write(&buf, sample(), Format("yaml")); err == nil {
		t.Error("expected error for unknown format")
	}
}

package exporter

import (
	"encoding/csv"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCSVWriteRowNeutralizesFormulaPrefix(t *testing.T) {
	path := filepath.Join(t.TempDir(), "export.csv")
	writer, err := newCSVLedgerFileWriter(path, []string{"name", "value"})
	if err != nil {
		t.Fatalf("newCSVLedgerFileWriter: %v", err)
	}
	rows := [][]string{
		{"=cmd|' /C calc'!A0", "normal"},
		{"+1+1", "-1"},
		{"@SUM(A1)", " =1+1"},
		{"\t=1", "text"},
	}
	for _, row := range rows {
		if err := writer.WriteRow(row); err != nil {
			t.Fatalf("WriteRow(%v): %v", row, err)
		}
	}
	if err := writer.Complete(); err != nil {
		t.Fatalf("Complete: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read file: %v", err)
	}
	reader := csv.NewReader(strings.NewReader(strings.TrimPrefix(string(data), "\xEF\xBB\xBF")))
	records, err := reader.ReadAll()
	if err != nil {
		t.Fatalf("read csv: %v", err)
	}
	if len(records) != len(rows)+1 {
		t.Fatalf("records = %d, want %d", len(records), len(rows)+1)
	}
	want := [][]string{
		{"'=cmd|' /C calc'!A0", "normal"},
		{"'+1+1", "'-1"},
		{"'@SUM(A1)", "' =1+1"},
		{"'\t=1", "text"},
	}
	for i, row := range want {
		got := records[i+1]
		for j := range row {
			if got[j] != row[j] {
				t.Fatalf("row %d col %d = %q, want %q", i, j, got[j], row[j])
			}
		}
	}
}

package exportx

import (
	"encoding/csv"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"
)

func TestCSVWriteNeutralizesFormulaPrefix(t *testing.T) {
	path := filepath.Join(t.TempDir(), "export.csv")
	writer, err := NewWriter(FormatCSV, path, []string{"name", "value"})
	if err != nil {
		t.Fatalf("NewWriter: %v", err)
	}
	defer writer.Close()
	rows := [][]string{
		{"=cmd|' /C calc'!A0", "normal"},
		{"+1+1", "-1"},
		{"@SUM(A1)", " =1+1"},
		{"\t=1", "text"},
	}
	for _, row := range rows {
		if err := writer.Write(row); err != nil {
			t.Fatalf("Write(%v): %v", row, err)
		}
	}
	if err := writer.Complete(); err != nil {
		t.Fatalf("Complete: %v", err)
	}
	records := readCSVRecords(t, path, ',', true)
	if len(records) != len(rows)+1 {
		t.Fatalf("records = %d, want %d", len(records), len(rows)+1)
	}
	want := [][]string{
		{"'=cmd|' /C calc'!A0", "normal"},
		{"'+1+1", "'-1"},
		{"'@SUM(A1)", "' =1+1"},
		{"'\t=1", "text"},
	}
	assertCSVRows(t, records[1:], want)
}

func TestNewWriterCSVOptions(t *testing.T) {
	path := filepath.Join(t.TempDir(), "export.csv")
	writer, err := NewWriter(FormatCSV, path, []string{"name", "value"},
		WithCSVComma(';'),
		WithCSVBOM(false),
		WithFormulaNeutralization(false),
	)
	if err != nil {
		t.Fatalf("NewWriter: %v", err)
	}
	defer writer.Close()
	if err := writer.Write([]string{"=1+1", "a;b"}); err != nil {
		t.Fatalf("Write: %v", err)
	}
	if err := writer.Complete(); err != nil {
		t.Fatalf("Complete: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read file: %v", err)
	}
	if strings.HasPrefix(string(data), "\xEF\xBB\xBF") {
		t.Fatal("CSV unexpectedly contains BOM")
	}
	records := readCSVRecords(t, path, ';', false)
	assertCSVRows(t, records[1:], [][]string{{"=1+1", "a;b"}})
}

func TestCSVCellWriterFormatsValues(t *testing.T) {
	path := filepath.Join(t.TempDir(), "export.csv")
	writer, err := NewWriter(FormatCSV, path, []string{"name", "count"})
	if err != nil {
		t.Fatalf("NewWriter: %v", err)
	}
	cellWriter, ok := writer.(CellWriter)
	if !ok {
		t.Fatal("CSV writer should implement CellWriter")
	}
	if err := cellWriter.WriteCells([]Cell{{Value: "A"}, {Value: 42}}); err != nil {
		t.Fatalf("WriteCells: %v", err)
	}
	if err := writer.Complete(); err != nil {
		t.Fatalf("Complete: %v", err)
	}
	records := readCSVRecords(t, path, ',', true)
	assertCSVRows(t, records[1:], [][]string{{"A", "42"}})
}

func TestXLSXCellWriterSupportsTypedValuesAndStyle(t *testing.T) {
	path := filepath.Join(t.TempDir(), "export.xlsx")
	writer, err := NewWriter(FormatXLSX, path, []string{"name", "count"}, WithSheetName("自定义"))
	if err != nil {
		t.Fatalf("NewWriter: %v", err)
	}
	defer writer.Close()
	cellWriter, ok := writer.(CellWriter)
	if !ok {
		t.Fatal("XLSX writer should implement CellWriter")
	}
	styleRegistrar, ok := writer.(StyleRegistrar)
	if !ok {
		t.Fatal("XLSX writer should implement StyleRegistrar")
	}
	styleID, err := styleRegistrar.NewStyle(&excelize.Style{NumFmt: 1})
	if err != nil {
		t.Fatalf("NewStyle: %v", err)
	}
	if err := cellWriter.WriteCells([]Cell{{Value: "A"}, {Value: int64(42), StyleID: styleID}}); err != nil {
		t.Fatalf("WriteCells: %v", err)
	}
	if err := writer.Complete(); err != nil {
		t.Fatalf("Complete: %v", err)
	}

	file, err := excelize.OpenFile(path)
	if err != nil {
		t.Fatalf("OpenFile: %v", err)
	}
	defer file.Close()
	sheets := file.GetSheetList()
	if len(sheets) != 1 || sheets[0] != "自定义" {
		t.Fatalf("sheets = %v, want [自定义]", sheets)
	}
	value, err := file.GetCellValue("自定义", "B2")
	if err != nil {
		t.Fatalf("GetCellValue: %v", err)
	}
	if value != "42" {
		t.Fatalf("B2 value = %q, want 42", value)
	}
	gotStyle, err := file.GetCellStyle("自定义", "B2")
	if err != nil {
		t.Fatalf("GetCellStyle: %v", err)
	}
	if gotStyle != styleID {
		t.Fatalf("B2 style = %d, want %d", gotStyle, styleID)
	}
}

func TestXLSXWriterReusesPooledCellsWithVariableColumns(t *testing.T) {
	path := filepath.Join(t.TempDir(), "variable.xlsx")
	writer, err := NewWriter(FormatXLSX, path, []string{"a", "b", "c"})
	if err != nil {
		t.Fatalf("NewWriter: %v", err)
	}
	defer writer.Close()
	rows := [][]string{
		{"r1c1", "r1c2", "r1c3"},
		{"r2c1"},
		{"r3c1", "r3c2"},
		{"r4c1", "r4c2", "r4c3"},
	}
	for i, row := range rows {
		if err := writer.Write(row); err != nil {
			t.Fatalf("Write row %d: %v", i, err)
		}
	}
	if err := writer.Complete(); err != nil {
		t.Fatalf("Complete: %v", err)
	}

	file, err := excelize.OpenFile(path)
	if err != nil {
		t.Fatalf("OpenFile: %v", err)
	}
	defer file.Close()
	for rowIndex, row := range rows {
		for colIndex, want := range row {
			axis, err := excelize.CoordinatesToCellName(colIndex+1, rowIndex+2)
			if err != nil {
				t.Fatalf("CoordinatesToCellName: %v", err)
			}
			got, err := file.GetCellValue("台账", axis)
			if err != nil {
				t.Fatalf("GetCellValue(%s): %v", axis, err)
			}
			if got != want {
				t.Fatalf("%s = %q, want %q", axis, got, want)
			}
		}
	}
	if got, err := file.GetCellValue("台账", "C3"); err != nil || got != "" {
		t.Fatalf("C3 = %q, err=%v, want empty after shorter row", got, err)
	}
}

func TestCloseRemovesTemporaryFileAndIsIdempotent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "aborted.csv")
	writer, err := NewWriter(FormatCSV, path, []string{"name"})
	if err != nil {
		t.Fatalf("NewWriter: %v", err)
	}
	if err := writer.Write([]string{"value"}); err != nil {
		t.Fatalf("Write: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("first Close: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("temp file still exists or stat error: %v", err)
	}
}

func TestNewWriterRejectsInvalidInput(t *testing.T) {
	if _, err := NewWriter("txt", filepath.Join(t.TempDir(), "x.txt"), []string{"name"}); err == nil {
		t.Fatal("NewWriter unsupported format error = nil")
	}
	path := filepath.Join(t.TempDir(), "bad.csv")
	if _, err := NewWriter(FormatCSV, path, []string{"name"}, WithCSVComma(0)); err == nil {
		t.Fatal("NewWriter invalid comma error = nil")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("failed CSV initialization left temp file: %v", err)
	}
}

func readCSVRecords(t *testing.T, path string, comma rune, hasBOM bool) [][]string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read file: %v", err)
	}
	content := string(data)
	if hasBOM {
		content = strings.TrimPrefix(content, "\xEF\xBB\xBF")
	}
	reader := csv.NewReader(strings.NewReader(content))
	reader.Comma = comma
	records, err := reader.ReadAll()
	if err != nil {
		t.Fatalf("read csv: %v", err)
	}
	return records
}

func assertCSVRows(t *testing.T, got, want [][]string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("row count = %d, want %d", len(got), len(want))
	}
	for i, row := range want {
		if len(got[i]) != len(row) {
			t.Fatalf("row %d col count = %d, want %d", i, len(got[i]), len(row))
		}
		for j := range row {
			if got[i][j] != row[j] {
				t.Fatalf("row %d col %d = %q, want %q", i, j, got[i][j], row[j])
			}
		}
	}
}

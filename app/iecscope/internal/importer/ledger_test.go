package importer

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"
	"golang.org/x/text/encoding/simplifiedchinese"

	"zero-service/common/iec104/util"
	"zero-service/common/importx"
)

func TestParseDeviceLedgerCSV(t *testing.T) {
	csvText := "\ufeff场站,设备编号,设备名称,设备类型,机构编码\n" +
		"S1,D1,设备1,一次设备,dept-1\n" +
		"\n" +
		"S1,D1,设备1-新,一次设备,dept-2\n" +
		"S2,D1,跨站设备,一次设备,dept-3\n"
	rows, skipped, err := ParseDeviceLedger("设备台账.csv", []byte(csvText), 100)
	if err != nil {
		t.Fatalf("ParseDeviceLedger: %v", err)
	}
	if skipped != 1 || len(rows) != 2 {
		t.Fatalf("rows=%d skipped=%d, want 2/1", len(rows), skipped)
	}
	if rows[0].Station != "S1" || rows[0].DeviceID != "D1" || rows[0].DeviceName != "设备1-新" || rows[0].DeptCode != "dept-2" {
		t.Fatalf("first row = %+v", rows[0])
	}
	if rows[1].Station != "S2" || rows[1].DeviceID != "D1" {
		t.Fatalf("second row = %+v", rows[1])
	}
}

func TestParseDeviceLedgerValidation(t *testing.T) {
	csvText := "场站,设备ID,设备名称,设备类型,机构编码\nS1,D1,ok,一次设备,dept-1\nS1,D 2,bad,一次设备,dept-1\n"
	_, _, err := ParseDeviceLedger("device.csv", []byte(csvText), 100)
	if err == nil || !strings.Contains(err.Error(), "第 3 行") {
		t.Fatalf("err = %v, want row 3 error", err)
	}
	_, _, err = ParseDeviceLedger("device.csv", []byte("设备名称,设备ID\n设备1,D1\n"), 100)
	if err == nil || !strings.Contains(err.Error(), "缺少必需列") || !strings.Contains(err.Error(), "场站") {
		t.Fatalf("missing header err = %v", err)
	}
}

func TestLedgerRequiresDeptCode(t *testing.T) {
	for _, suffix := range []string{"", ",   ", "," + strings.Repeat("部", 65)} {
		header := ""
		if suffix != "" {
			header = ",机构编码"
		}
		_, _, deviceErr := ParseDeviceLedger("d.csv", []byte("场站,设备ID,设备名称,设备类型"+header+"\nS1,D1,设备1,一次设备"+suffix), 100)
		_, _, pointErr := ParsePointLedger("p.csv", []byte("场站,链路业务键,COA,IOA,点位类型"+header+"\nS1,link-1,1,101,1"+suffix), 100)
		for _, err := range []error{deviceErr, pointErr} {
			if err == nil || !strings.Contains(err.Error(), "机构编码") {
				t.Fatalf("suffix %q: %v", suffix, err)
			}
		}
	}
}

func TestParsePointLedgerCSV(t *testing.T) {
	header := []string{"场站", "链路业务键", "COA", "IOA", "设备ID", "点位名称", "业务类型编码", "点位类型", "允许推送", "备注", "扩展1", "扩展2", "扩展3", "扩展4", "扩展5", "机构编码"}
	rowA := []string{"S1", "link-1", "1", "101", "dev-1", "温度", "telemetry", "短浮点遥测", "0", "备注", "alarm", "", "", "", "", "dept-1"}
	rowB := []string{"S1", "link-1", "1", "101", "dev-2", "温度-覆盖", "telemetry", "TYPE_INVALID", "0", "备注", "normal", "", "", "", "", "dept-2"}
	rowC := []string{"S1", "link-1", "2", "102", "", "未分配", "", "2", "1", "备注", "", "", "", "", "", "dept-3"}
	csvText := strings.Join(header, ",") + "\n" +
		strings.Join(rowA, ",") + "\n" +
		strings.Join(rowB, ",") + "\n" +
		strings.Join(rowC, ",") + "\n"

	// 第二行点位类型故意非法，先校验错误定位。
	_, _, err := ParsePointLedger("点表台账.csv", []byte(csvText), 100)
	if err == nil || !strings.Contains(err.Error(), "第 3 行") || !strings.Contains(err.Error(), "点位类型") {
		t.Fatalf("invalid point type err = %v", err)
	}

	rowB[7] = "MEASURED_FLOAT"
	csvText = strings.Join(header, ",") + "\n" +
		strings.Join(rowA, ",") + "\n" +
		strings.Join(rowB, ",") + "\n" +
		strings.Join(rowC, ",") + "\n"
	rows, skipped, err := ParsePointLedger("点表台账.csv", []byte(csvText), 100)
	if err != nil {
		t.Fatalf("ParsePointLedger: %v", err)
	}
	if skipped != 1 || len(rows) != 2 {
		t.Fatalf("rows=%d skipped=%d, want 2/1", len(rows), skipped)
	}
	first := rows[0]
	linkID := util.LinkIDFromKey("link-1")
	if first.LinkID != linkID || first.PointID != util.PointID(linkID, 1, 101) {
		t.Fatalf("derived ids = %q/%q", first.LinkID, first.PointID)
	}
	if first.DeviceID != "dev-2" || first.PointName != "温度-覆盖" || first.PointType != 7 {
		t.Fatalf("first row = %+v", first)
	}
	if first.EnablePush == nil || *first.EnablePush != 0 {
		t.Fatalf("first EnablePush = %v, want 0", first.EnablePush)
	}
	if first.DeptCode != "dept-2" || first.Ext1 != "normal" {
		t.Fatalf("first ext/dept = %+v", first)
	}
	second := rows[1]
	if second.DeviceID != util.Unassigned || second.BusinessType != util.Unassigned || second.PointType != 2 {
		t.Fatalf("second row = %+v", second)
	}
	if second.EnablePush == nil || *second.EnablePush != 1 {
		t.Fatalf("second EnablePush = %v, want 1", second.EnablePush)
	}
}

func TestParsePointLedgerRejectsBlankPointType(t *testing.T) {
	header := "场站,链路业务键,COA,IOA,点位类型,机构编码\n"
	row := "S1,link-1,1,101,,dept-1\n"
	var (
		valid  []PointImportRow
		issues []importx.Issue
	)
	err := ScanPointLedger("点表台账.csv", []byte(header+row), 100, func(row PointImportRow) error {
		valid = append(valid, row)
		return nil
	}, func(issue importx.Issue) error {
		issues = append(issues, issue)
		return nil
	})
	if err != nil {
		t.Fatalf("ScanPointLedger: %v", err)
	}
	if len(valid) != 0 || len(issues) != 1 || !strings.Contains(issues[0].Reason, "点位类型不能为空") {
		t.Fatalf("valid=%d issues=%+v, want blank pointType rejected", len(valid), issues)
	}
	_, _, err = ParsePointLedger("点表台账.csv", []byte("场站,链路业务键,COA,IOA\nS1,link-1,1,101\n"), 100)
	if err == nil || !strings.Contains(err.Error(), "缺少必需列") || !strings.Contains(err.Error(), "点位类型") {
		t.Fatalf("missing pointType header err = %v", err)
	}
}

func TestParsePointLedgerRejectsZeroCOA(t *testing.T) {
	header := "场站,链路业务键,COA,IOA,点位类型\n"
	csvText := header + "S1,link-1,0,101,1\n"
	var (
		valid  []PointImportRow
		issues []importx.Issue
	)
	err := ScanPointLedger("点表台账.csv", []byte(csvText), 100, func(row PointImportRow) error {
		valid = append(valid, row)
		return nil
	}, func(issue importx.Issue) error {
		issues = append(issues, issue)
		return nil
	})
	if err != nil {
		t.Fatalf("ScanPointLedger: %v", err)
	}
	if len(valid) != 0 || len(issues) != 1 {
		t.Fatalf("valid=%d issues=%d, want 0/1", len(valid), len(issues))
	}
	if issues[0].Reason == "" || !strings.Contains(issues[0].Reason, "COA 超出范围 [1, 65535]") {
		t.Fatalf("issue = %+v", issues[0])
	}
}

func TestScanDeviceLedgerRejectsInvalidRowAndContinues(t *testing.T) {
	csvText := "场站,设备ID,设备名称,设备类型,机构编码\nS1,D1,设备1,一次设备,dept-1\nS1,D 2,坏设备,一次设备,dept-1\nS1,D3,设备3,一次设备,dept-3\n"
	var (
		valid  []DeviceImportRow
		issues []importx.Issue
	)
	err := ScanDeviceLedger("device.csv", []byte(csvText), 100, func(row DeviceImportRow) error {
		valid = append(valid, row)
		return nil
	}, func(issue importx.Issue) error {
		issues = append(issues, issue)
		return nil
	})
	if err != nil {
		t.Fatalf("ScanDeviceLedger: %v", err)
	}
	if len(valid) != 2 || valid[0].DeviceID != "D1" || valid[1].DeviceID != "D3" {
		t.Fatalf("valid rows = %+v", valid)
	}
	if len(issues) != 1 || issues[0].RowNumber != 3 || !strings.Contains(issues[0].Reason, "设备ID") {
		t.Fatalf("issues = %+v", issues)
	}
	if len(issues[0].Values) != 5 || issues[0].Values[0] != "S1" || issues[0].Values[1] != "D 2" || issues[0].Values[2] != "坏设备" || issues[0].Values[3] != "一次设备" {
		t.Fatalf("issue values = %+v", issues[0].Values)
	}
}

func TestParseLedgerXLSXPreservesExcelRowNumber(t *testing.T) {
	file := excelize.NewFile()
	sheet := file.GetSheetName(0)
	rows := [][]string{
		{"场站", "设备ID", "设备名称", "设备类型", "机构编码"},
		{"S1", "D1", "设备1", "一次设备", "dept-1"},
	}
	// 第 2 行合法，第 5 行非法，中间空行应保持 Excel 实际行号。
	_ = file.SetSheetRow(sheet, "A1", &rows[0])
	_ = file.SetSheetRow(sheet, "A2", &rows[1])
	_ = file.SetSheetRow(sheet, "A5", &[]any{"S1", "D 5", "坏设备", "一次设备", "dept-1"})
	var buf bytes.Buffer
	if err := file.Write(&buf); err != nil {
		t.Fatalf("Write xlsx: %v", err)
	}
	_, _, err := ParseDeviceLedger("设备台账.xlsx", buf.Bytes(), 100)
	if err == nil || !strings.Contains(err.Error(), "第 5 行") {
		t.Fatalf("err = %v, want row 5 error", err)
	}
}

func TestParseLedgerXLSX(t *testing.T) {
	data := buildTestXLSX(t, []string{
		"设备表台账",
		"场站\t设备ID\t设备名称\t设备类型\t机构编码\t允许推送",
		"S1\tD1\t设备1\t一次设备\tdept-1\t是",
	})
	// 设备台账不包含允许推送列，仅验证标题行跳过、共享字符串与 inlineStr 混合解析。
	rows, skipped, err := ParseDeviceLedger("设备台账.xlsx", data, 100)
	if err != nil {
		t.Fatalf("ParseDeviceLedger xlsx: %v", err)
	}
	if skipped != 0 || len(rows) != 1 || rows[0].Station != "S1" || rows[0].DeviceID != "D1" || rows[0].DeviceName != "设备1" {
		t.Fatalf("xlsx rows=%+v skipped=%d", rows, skipped)
	}
}

func TestScanDeviceLedgerFileCSVAndXLSX(t *testing.T) {
	dir := t.TempDir()
	scanFile := func(fileName string) []DeviceImportRow {
		t.Helper()
		var rows []DeviceImportRow
		if err := ScanDeviceLedgerFile(fileName, filepath.Join(dir, "ledger"), 100, func(row DeviceImportRow) error {
			rows = append(rows, row)
			return nil
		}, nil); err != nil {
			t.Fatalf("ScanDeviceLedgerFile(%s): %v", fileName, err)
		}
		return rows
	}

	utf8CSV := "\ufeff场站,设备ID,设备名称,设备类型,机构编码\nS1,D1,\"设备\n多行\",一次设备,dept-1\n"
	if err := os.WriteFile(filepath.Join(dir, "ledger"), []byte(utf8CSV), 0o644); err != nil {
		t.Fatalf("write utf8 csv: %v", err)
	}
	rows := scanFile("设备台账.csv")
	if len(rows) != 1 || rows[0].DeviceID != "D1" || rows[0].DeviceName != "设备\n多行" || rows[0].DeviceType != "一次设备" || rows[0].DeptCode != "dept-1" {
		t.Fatalf("utf8 csv rows = %+v", rows)
	}

	gbCSV, err := simplifiedchinese.GB18030.NewEncoder().Bytes([]byte("场站,设备ID,设备名称,设备类型,机构编码\nS1,D2,设备2,一次设备,dept-1\n"))
	if err != nil {
		t.Fatalf("encode GB18030: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "ledger"), gbCSV, 0o644); err != nil {
		t.Fatalf("write gb18030 csv: %v", err)
	}
	rows = scanFile("设备台账.csv")
	if len(rows) != 1 || rows[0].DeviceID != "D2" || rows[0].DeviceName != "设备2" {
		t.Fatalf("gb18030 csv rows = %+v", rows)
	}

	xlsxData := buildTestXLSX(t, []string{
		"设备表台账",
		"场站\t设备ID\t设备名称\t设备类型\t机构编码",
		"S1\tD3\t设备3\t一次设备\tdept-3",
	})
	if err := os.WriteFile(filepath.Join(dir, "ledger"), xlsxData, 0o644); err != nil {
		t.Fatalf("write xlsx: %v", err)
	}
	rows = scanFile("设备台账.xlsx")
	if len(rows) != 1 || rows[0].DeviceID != "D3" || rows[0].DeviceName != "设备3" {
		t.Fatalf("xlsx file rows = %+v", rows)
	}
}

func TestIsValidUTF8StreamChunkBoundary(t *testing.T) {
	valid := append(bytes.Repeat([]byte("a"), 65535), []byte("设备1")...)
	if ok, err := isValidUTF8Stream(bytes.NewReader(valid)); err != nil || !ok {
		t.Fatalf("valid UTF-8 at chunk boundary = (%v,%v), want (true,nil)", ok, err)
	}
	invalid := append(bytes.Repeat([]byte("a"), 65534), 0xB3, 0xA1)
	if ok, err := isValidUTF8Stream(bytes.NewReader(invalid)); err != nil || ok {
		t.Fatalf("invalid UTF-8 = (%v,%v), want (false,nil)", ok, err)
	}
}

func buildTestXLSX(t *testing.T, sheetLines []string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	files := map[string]string{
		"[Content_Types].xml":        `<?xml version="1.0" encoding="UTF-8"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/><Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/><Override PartName="/xl/worksheets/sheet1.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/></Types>`,
		"_rels/.rels":                `<?xml version="1.0" encoding="UTF-8"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/></Relationships>`,
		"xl/workbook.xml":            `<?xml version="1.0" encoding="UTF-8"?><workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets><sheet name="Sheet1" sheetId="1" r:id="rId1"/></sheets></workbook>`,
		"xl/_rels/workbook.xml.rels": `<?xml version="1.0" encoding="UTF-8"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet1.xml"/></Relationships>`,
	}
	// 第一张表用 sharedStrings，第二张表用 inlineStr 验证两种文本解析。
	var sst strings.Builder
	sst.WriteString(`<?xml version="1.0" encoding="UTF-8"?><sst xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">`)
	var sheet strings.Builder
	sheet.WriteString(`<?xml version="1.0" encoding="UTF-8"?><worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData>`)
	stringIndex := 0
	for i, line := range sheetLines {
		sheet.WriteString(`<row r="` + strconv.Itoa(i+1) + `">`)
		for col, cell := range strings.Split(line, "\t") {
			sst.WriteString(`<si><t>` + xmlEscape(cell) + `</t></si>`)
			sheet.WriteString(`<c r="` + string(rune('A'+col)) + strconv.Itoa(i+1) + `" t="s"><v>` + strconv.Itoa(stringIndex) + `</v></c>`)
			stringIndex++
		}
		sheet.WriteString(`</row>`)
	}
	sst.WriteString(`</sst>`)
	sheet.WriteString(`</sheetData></worksheet>`)
	files["xl/sharedStrings.xml"] = sst.String()
	files["xl/worksheets/sheet1.xml"] = sheet.String()
	for name, content := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatalf("zip create %s: %v", name, err)
		}
		if _, err := w.Write([]byte(content)); err != nil {
			t.Fatalf("zip write %s: %v", name, err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("zip close: %v", err)
	}
	return buf.Bytes()
}

func xmlEscape(value string) string {
	replacer := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;")
	return replacer.Replace(value)
}

func TestFrontendLedgerTemplatesParse(t *testing.T) {
	cases := []struct {
		file   string
		cols   []ledgerColumnSpec
		fields []string
	}{
		{"device-ledger-template.xlsx", deviceLedgerColumns, []string{"station", "deviceId", "deviceName", "deviceType", "deptCode"}},
		{"point-ledger-template.xlsx", pointLedgerColumns, []string{"station", "linkKey", "coa", "ioa", "pointName", "deviceId", "businessType", "pointType", "enablePush", "description", "ext1", "ext2", "ext3", "ext4", "ext5", "deptCode"}},
	}
	for _, tc := range cases {
		path := filepath.Join("..", "..", "..", "..", "web", "iecscope", "public", "templates", tc.file)
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read template %s: %v", tc.file, err)
		}
		rows, err := parseLedgerSheet(data, tc.file, 100)
		if err != nil {
			t.Fatalf("parse template %s: %v", tc.file, err)
		}
		headerIndex, headers, err := locateHeader(rows, tc.cols)
		if err != nil {
			t.Fatalf("locate header %s: %v", tc.file, err)
		}
		if headerIndex != 0 {
			t.Fatalf("%s header index = %d, want 0", tc.file, headerIndex)
		}
		for _, field := range tc.fields {
			if _, ok := headers[field]; !ok {
				t.Fatalf("%s missing column %s", tc.file, field)
			}
		}
		assertTemplateHeaderStyle(t, tc.file, data)
		assertTemplateRequiredMarks(t, tc.file, data, tc.cols)
		if tc.file == "point-ledger-template.xlsx" {
			assertPointTemplateValidations(t, data)
		}
	}
}

func assertTemplateRequiredMarks(t *testing.T, fileName string, data []byte, specs []ledgerColumnSpec) {
	t.Helper()
	file, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("open template %s: %v", fileName, err)
	}
	defer func() { _ = file.Close() }()
	for i, spec := range specs {
		cell, err := excelize.CoordinatesToCellName(i+1, 1)
		if err != nil {
			t.Fatalf("cell name %s col %d: %v", fileName, i+1, err)
		}
		got, err := file.GetCellValue("台账", cell)
		if err != nil {
			t.Fatalf("get cell %s %s: %v", fileName, cell, err)
		}
		want := spec.display
		if spec.required {
			want += "*"
		}
		if got != want {
			t.Fatalf("%s %s header = %q, want %q", fileName, cell, got, want)
		}
		if !spec.required {
			continue
		}
		runs, err := file.GetCellRichText("台账", cell)
		if err != nil {
			t.Fatalf("get rich text %s %s: %v", fileName, cell, err)
		}
		if len(runs) != 2 || runs[1].Text != "*" || runs[1].Font == nil || !strings.EqualFold(runs[1].Font.Color, "FF0000") {
			t.Fatalf("%s %s required mark runs = %+v, want red *", fileName, cell, runs)
		}
	}
}

func TestParseLedgerHeadersIgnoreRequiredMarker(t *testing.T) {
	deviceCSV := "场站*,设备ID*,设备名称*,设备类型*,机构编码*\nS1,D1,设备1,一次设备,dept-1\n"
	deviceRows, skipped, err := ParseDeviceLedger("device.csv", []byte(deviceCSV), 100)
	if err != nil {
		t.Fatalf("ParseDeviceLedger with required marks: %v", err)
	}
	if skipped != 0 || len(deviceRows) != 1 || deviceRows[0].DeviceName != "设备1" {
		t.Fatalf("device rows=%+v skipped=%d", deviceRows, skipped)
	}
	pointCSV := "场站*,链路业务键*,COA*,IOA*,点位类型*,设备ID,机构编码*\nS1,link-1,1,101,1,dev-1,dept-1\n"
	pointRows, skipped, err := ParsePointLedger("point.csv", []byte(pointCSV), 100)
	if err != nil {
		t.Fatalf("ParsePointLedger with required marks: %v", err)
	}
	if skipped != 0 || len(pointRows) != 1 || pointRows[0].DeviceID != "dev-1" {
		t.Fatalf("point rows=%+v skipped=%d", pointRows, skipped)
	}
}

func assertTemplateHeaderStyle(t *testing.T, fileName string, data []byte) {
	t.Helper()
	file, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("open template %s: %v", fileName, err)
	}
	defer func() { _ = file.Close() }()
	styleID, err := file.GetCellStyle("台账", "A1")
	if err != nil {
		t.Fatalf("get header style %s: %v", fileName, err)
	}
	style, err := file.GetStyle(styleID)
	if err != nil {
		t.Fatalf("get style %s: %v", fileName, err)
	}
	if style.Font == nil || !style.Font.Bold {
		t.Fatalf("%s header font is not bold", fileName)
	}
	if style.Fill.Type != "pattern" || len(style.Fill.Color) == 0 || !strings.EqualFold(style.Fill.Color[0], "D9D9D9") {
		t.Fatalf("%s header fill = %+v, want gray D9D9D9", fileName, style.Fill)
	}
}

func assertPointTemplateValidations(t *testing.T, data []byte) {
	t.Helper()
	file, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("open point template: %v", err)
	}
	defer func() { _ = file.Close() }()
	validations, err := file.GetDataValidations("台账")
	if err != nil {
		t.Fatalf("get point template validations: %v", err)
	}
	bySqref := make(map[string]*excelize.DataValidation, len(validations))
	for _, dv := range validations {
		bySqref[dv.Sqref] = dv
	}
	if _, ok := bySqref["G2:G1048576"]; ok {
		t.Fatal("business type column should not have a fixed dropdown validation")
	}
	cases := []struct {
		sqref      string
		want       []string
		allowBlank bool
	}{
		{"H2:H1048576", []string{"单点遥信", "双点遥信", "标度化遥测", "归一化遥测", "步位置", "32位状态", "短浮点遥测", "累计量", "继电保护事件", "继电保护成组启动事件", "继电保护成组输出电路", "带变位检出的成组单点"}, false},
		{"I2:I1048576", []string{"是", "否"}, true},
	}
	for _, tc := range cases {
		dv, ok := bySqref[tc.sqref]
		if !ok {
			t.Fatalf("missing data validation on %s", tc.sqref)
		}
		if dv.Type != "list" || !dv.ShowErrorMessage || dv.AllowBlank != tc.allowBlank {
			t.Fatalf("validation on %s = %+v, want list with error alert and allowBlank=%v", tc.sqref, dv, tc.allowBlank)
		}
		got := parseDropListFormula(dv.Formula1)
		if strings.Join(got, ",") != strings.Join(tc.want, ",") {
			t.Fatalf("validation on %s options = %v, want %v", tc.sqref, got, tc.want)
		}
		for _, option := range got {
			switch tc.sqref[0] {
			case 'H':
				if _, err := parsePointTypeCell(option); err != nil {
					t.Fatalf("point type option %q rejected by parser: %v", option, err)
				}
			case 'I':
				if _, err := parseEnablePushCell(option); err != nil {
					t.Fatalf("enable push option %q rejected by parser: %v", option, err)
				}
			}
		}
	}
}

func parseDropListFormula(formula string) []string {
	formula = strings.TrimSpace(formula)
	formula = strings.TrimPrefix(formula, `"`)
	formula = strings.TrimSuffix(formula, `"`)
	if formula == "" {
		return nil
	}
	return strings.Split(formula, ",")
}

func TestParsePointLedgerAcceptsLegacyLinkKeyHeader(t *testing.T) {
	csvText := "场站,装置业务键,COA,IOA,点位类型,机构编码\nS1,link-1,1,101,1,dept-1\n"
	rows, skipped, err := ParsePointLedger("历史模板.csv", []byte(csvText), 100)
	if err != nil {
		t.Fatalf("ParsePointLedger legacy header: %v", err)
	}
	if skipped != 0 || len(rows) != 1 || rows[0].LinkKey != "link-1" {
		t.Fatalf("rows=%d skipped=%d rows=%+v", len(rows), skipped, rows)
	}
}

func TestParseDeviceLedgerDeviceTypeFreeText(t *testing.T) {
	csvText := "场站,设备ID,设备名称,设备类型,机构编码\nS1,D1,设备1,保护装置-A,dept-1\n"
	rows, skipped, err := ParseDeviceLedger("device.csv", []byte(csvText), 100)
	if err != nil {
		t.Fatalf("ParseDeviceLedger: %v", err)
	}
	if skipped != 0 || len(rows) != 1 || rows[0].DeviceType != "保护装置-A" {
		t.Fatalf("rows=%+v skipped=%d", rows, skipped)
	}
	blankTypeCSV := "场站,设备ID,设备名称,设备类型,机构编码\nS1,D2,设备2,,dept-1\n"
	if _, _, err := ParseDeviceLedger("device.csv", []byte(blankTypeCSV), 100); err == nil || !strings.Contains(err.Error(), "设备类型不能为空") {
		t.Fatalf("blank device type err = %v, want required error", err)
	}
}

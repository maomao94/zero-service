package importer

import (
	"bufio"
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/xuri/excelize/v2"
	"github.com/zeromicro/go-zero/core/logx"
	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/transform"
)

const (
	// maxWorkbookDecompressedBytes XLSX 工作簿解压后总大小上限，防止压缩炸弹占用过多空间。
	// 导出上限为 100 万行，实测 100 万行点表导出的 sheet XML 解压后约 960MB，需留足余量；
	// 解析按流式读取，超出 maxSheetMemoryBytes 的工作表由 excelize 落临时文件，不会整体驻留内存。
	maxWorkbookDecompressedBytes = 4 << 30
	// maxSheetMemoryBytes XLSX 工作表/共享字符串在内存中展开的上限，超过后由 excelize 落临时文件。
	maxSheetMemoryBytes = 16 << 20
	// maxLedgerColumns 单个台账工作表允许读取的最大列数，防止异常样式列撑爆内存。
	maxLedgerColumns = 128
	// maxHeaderScanRows 表头探测最多扫描的非空行数（兼容首行标题）。
	maxHeaderScanRows = 10
)

type ledgerSheetRow struct {
	Number int
	Cells  []string
}

// parseLedgerSheet 解析台账表格为行数据（测试/小文件辅助；导入执行路径使用 iterateLedgerSheet 流式消费）。
func parseLedgerSheet(data []byte, fileName string, maxRows int) ([]ledgerSheetRow, error) {
	var rows []ledgerSheetRow
	if err := iterateLedgerSheet(data, fileName, func(row ledgerSheetRow) error {
		rows = append(rows, row)
		if maxRows > 0 && len(rows) > maxRows+maxHeaderScanRows {
			return fmt.Errorf("台账数据超过最大行数限制（%d 行）", maxRows)
		}
		return nil
	}); err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, errors.New("台账文件为空")
	}
	return rows, nil
}

// iterateLedgerSheet 逐行流式解析 .xlsx / .csv 台账，不缓存整表行数据。
func iterateLedgerSheet(data []byte, fileName string, emit func(ledgerSheetRow) error) error {
	ext := strings.ToLower(filepath.Ext(strings.TrimSpace(fileName)))
	switch ext {
	case ".xls":
		return errors.New("仅支持 .xlsx 或 .csv 台账文件，请将旧版 .xls 另存为 .xlsx")
	case ".xlsx":
		return iterateXLSXRows(data, emit)
	case ".csv", ".txt":
		return iterateCSVRows(data, emit)
	}
	if bytes.HasPrefix(data, []byte("PK\x03\x04")) {
		return iterateXLSXRows(data, emit)
	}
	return iterateCSVRows(data, emit)
}

// iterateLedgerSheetFile 以文件流方式逐行解析 .xlsx / .csv 台账，不将整个文件读入内存。
func iterateLedgerSheetFile(filePath, fileName string, emit func(ledgerSheetRow) error) error {
	ext := strings.ToLower(filepath.Ext(strings.TrimSpace(fileName)))
	switch ext {
	case ".xls":
		return errors.New("仅支持 .xlsx 或 .csv 台账文件，请将旧版 .xls 另存为 .xlsx")
	case ".xlsx":
		return iterateXLSXRowsFile(filePath, emit)
	case ".csv", ".txt":
		return iterateCSVFileRows(filePath, emit)
	}
	isXLSX, err := isXLSXFile(filePath)
	if err != nil {
		return err
	}
	if isXLSX {
		return iterateXLSXRowsFile(filePath, emit)
	}
	return iterateCSVFileRows(filePath, emit)
}

func isXLSXFile(filePath string) (bool, error) {
	file, err := os.Open(filePath)
	if err != nil {
		return false, err
	}
	defer file.Close()
	header := make([]byte, 4)
	n, err := io.ReadFull(file, header)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
		return false, err
	}
	return n >= 4 && bytes.Equal(header, []byte("PK\x03\x04")), nil
}

type csvFileEncoding int

const (
	csvFileEncodingUTF8 csvFileEncoding = iota
	csvFileEncodingGB18030
)

func iterateCSVFileRows(filePath string, emit func(ledgerSheetRow) error) error {
	file, err := os.Open(filePath)
	if err != nil {
		return err
	}
	defer file.Close()

	encoding, err := detectCSVFileEncoding(file)
	if err != nil {
		return err
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return err
	}
	buffered := bufio.NewReaderSize(file, 64*1024)
	if err := discardUTF8BOM(buffered); err != nil {
		return err
	}
	var reader io.Reader = buffered
	if encoding == csvFileEncodingGB18030 {
		reader = transform.NewReader(buffered, simplifiedchinese.GB18030.NewDecoder())
	}
	return iterateCSVReader(reader, emit)
}

// detectCSVFileEncoding 流式校验整个文件是否合法 UTF-8：合法按 UTF-8 读取，否则按 GB18030 解码；
// 与 decodeCSVText 的编码判定口径保持一致，但只保留固定大小缓冲区。
func detectCSVFileEncoding(file *os.File) (csvFileEncoding, error) {
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return csvFileEncodingUTF8, err
	}
	buffered := bufio.NewReaderSize(file, 64*1024)
	if err := discardUTF8BOM(buffered); err != nil {
		return csvFileEncodingUTF8, err
	}
	valid, err := isValidUTF8Stream(buffered)
	if err != nil {
		return csvFileEncodingUTF8, err
	}
	if valid {
		return csvFileEncodingUTF8, nil
	}
	return csvFileEncodingGB18030, nil
}

var utf8BOM = []byte{0xEF, 0xBB, 0xBF}

func discardUTF8BOM(reader *bufio.Reader) error {
	head, err := reader.Peek(3)
	if err == nil && bytes.Equal(head, utf8BOM) {
		_, _ = reader.Discard(3)
		return nil
	}
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, bufio.ErrBufferFull) {
		return err
	}
	return nil
}

func isValidUTF8Stream(reader io.Reader) (bool, error) {
	buf := make([]byte, 64*1024)
	tail := make([]byte, 0, utf8.UTFMax)
	for {
		n, readErr := reader.Read(buf)
		if n > 0 {
			combined := make([]byte, 0, len(tail)+n)
			combined = append(combined, tail...)
			combined = append(combined, buf[:n]...)
			cut := trailingIncompleteUTF8(combined)
			if !utf8.Valid(combined[:len(combined)-cut]) {
				return false, nil
			}
			tail = append(tail[:0], combined[len(combined)-cut:]...)
		}
		if errors.Is(readErr, io.EOF) {
			return len(tail) == 0 || utf8.Valid(tail), nil
		}
		if readErr != nil {
			return false, readErr
		}
	}
}

// trailingIncompleteUTF8 返回末尾可能是合法 UTF-8 多字节字符前缀的字节数，交由下一个分片继续校验。
func trailingIncompleteUTF8(data []byte) int {
	if len(data) == 0 || data[len(data)-1] < utf8.RuneSelf {
		return 0
	}
	start := len(data) - 1
	for i := 0; i < utf8.UTFMax-1 && start > 0 && data[start] >= 0x80 && data[start] < 0xC0; i++ {
		start--
	}
	var need int
	switch lead := data[start]; {
	case lead >= 0xC2 && lead <= 0xDF:
		need = 2
	case lead >= 0xE0 && lead <= 0xEF:
		need = 3
	case lead >= 0xF0 && lead <= 0xF4:
		need = 4
	default:
		return 0
	}
	suffixLen := len(data) - start
	if suffixLen < need {
		return suffixLen
	}
	return 0
}

func iterateCSVRows(data []byte, emit func(ledgerSheetRow) error) error {
	text, err := decodeCSVText(data)
	if err != nil {
		return err
	}
	return iterateCSVReader(bytes.NewReader(text), emit)
}

func iterateCSVReader(source io.Reader, emit func(ledgerSheetRow) error) error {
	reader := csv.NewReader(source)
	reader.FieldsPerRecord = -1
	reader.LazyQuotes = true
	recordNumber := 0
	for {
		record, readErr := reader.Read()
		if errors.Is(readErr, io.EOF) {
			return nil
		}
		recordNumber++
		if readErr != nil {
			var parseErr *csv.ParseError
			if errors.As(readErr, &parseErr) {
				return fmt.Errorf("CSV 格式错误（第 %d 行）: %v", parseErr.StartLine, parseErr.Err)
			}
			return errors.New("CSV 解析失败")
		}
		if !cellsNonEmpty(record) {
			continue
		}
		if err := emit(ledgerSheetRow{Number: recordNumber, Cells: record}); err != nil {
			return err
		}
	}
}

func decodeCSVText(data []byte) ([]byte, error) {
	data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	if utf8.Valid(data) {
		return data, nil
	}
	decoded, err := simplifiedchinese.GB18030.NewDecoder().Bytes(data)
	if err != nil || !utf8.Valid(decoded) {
		return nil, errors.New("CSV 编码无法识别，请使用 UTF-8 或 GB18030 编码保存")
	}
	return decoded, nil
}

func iterateXLSXRows(data []byte, emit func(ledgerSheetRow) error) error {
	file, err := excelize.OpenReader(bytes.NewReader(data), excelize.Options{
		RawCellValue:      true,
		UnzipSizeLimit:    maxWorkbookDecompressedBytes,
		UnzipXMLSizeLimit: maxSheetMemoryBytes,
	})
	if err != nil {
		return xlsxOpenError(err)
	}
	defer func() { _ = file.Close() }()
	return iterateXLSXWorkbook(file, emit)
}

// iterateXLSXRowsFile 使用 excelize.OpenFile 基于文件随机读取流式解析工作表；
// 相比 OpenReader（内部会 io.ReadAll 整个文件），可避免把 XLSX 原始字节整体载入内存。
func iterateXLSXRowsFile(filePath string, emit func(ledgerSheetRow) error) error {
	file, err := excelize.OpenFile(filePath, excelize.Options{
		RawCellValue:      true,
		UnzipSizeLimit:    maxWorkbookDecompressedBytes,
		UnzipXMLSizeLimit: maxSheetMemoryBytes,
	})
	if err != nil {
		return xlsxOpenError(err)
	}
	defer func() { _ = file.Close() }()
	return iterateXLSXWorkbook(file, emit)
}

// xlsxOpenError 记录 excelize 的真实打开失败原因，并向用户返回不误导的错误提示。
func xlsxOpenError(err error) error {
	logx.Errorf("open xlsx workbook failed: %v", err)
	return errors.New("XLSX 工作簿解析失败，文件可能已损坏或解压后超出大小限制")
}

func iterateXLSXWorkbook(file *excelize.File, emit func(ledgerSheetRow) error) error {
	sheets := file.GetSheetList()
	if len(sheets) == 0 {
		return errors.New("XLSX 工作簿缺少工作表")
	}
	rows, err := file.Rows(sheets[0])
	if err != nil {
		return errors.New("打开 XLSX 工作表失败")
	}
	defer func() { _ = rows.Close() }()

	// Rows.Next 按实际行号逐行推进，缺失行会以空行补位，因此迭代序号即 Excel 行号。
	rowNumber := 0
	for rows.Next() {
		rowNumber++
		cells, err := rows.Columns()
		if err != nil {
			return errors.New("XLSX 工作表内容损坏")
		}
		if len(cells) > maxLedgerColumns {
			cells = cells[:maxLedgerColumns]
		}
		if !cellsNonEmpty(cells) {
			continue
		}
		if err := emit(ledgerSheetRow{Number: rowNumber, Cells: cells}); err != nil {
			return err
		}
	}
	if err := rows.Error(); err != nil {
		return errors.New("XLSX 工作表内容损坏")
	}
	return nil
}

func cellsNonEmpty(cells []string) bool {
	for _, cell := range cells {
		if strings.TrimSpace(cell) != "" {
			return true
		}
	}
	return false
}

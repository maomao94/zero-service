package exporter

import (
	"bufio"
	"encoding/csv"
	"errors"
	"os"
	"strconv"
	"strings"

	"github.com/xuri/excelize/v2"
)

const (
	exportSheetName      = "台账"
	exportColumnWidthMax = 256
)

// ledgerFileWriter 流式写入导出文件；所有行写完再 Complete 落盘，Abort 清理临时文件。
type ledgerFileWriter interface {
	WriteRow(values []string) error
	Complete() error
	Abort()
}

type csvLedgerFileWriter struct {
	file    *os.File
	buffer  *bufio.Writer
	writer  *csv.Writer
	closed  bool
	tmpPath string
}

func newCSVLedgerFileWriter(tmpPath string, headers []string) (*csvLedgerFileWriter, error) {
	file, err := os.OpenFile(tmpPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return nil, err
	}
	buffer := bufio.NewWriterSize(file, 128*1024)
	// 写入 UTF-8 BOM，保证 Excel 直接打开 CSV 中文不乱码；导入侧会自动去除 BOM。
	if _, err := buffer.WriteString("\xEF\xBB\xBF"); err != nil {
		_ = file.Close()
		_ = os.Remove(tmpPath)
		return nil, err
	}
	writer := csv.NewWriter(buffer)
	if err := writer.Write(headers); err != nil {
		_ = file.Close()
		_ = os.Remove(tmpPath)
		return nil, err
	}
	return &csvLedgerFileWriter{
		file:    file,
		buffer:  buffer,
		writer:  writer,
		tmpPath: tmpPath,
	}, nil
}

func (w *csvLedgerFileWriter) WriteRow(values []string) error {
	sanitized := make([]string, len(values))
	for i, value := range values {
		sanitized[i] = neutralizeCSVFormula(value)
	}
	return w.writer.Write(sanitized)
}

// neutralizeCSVFormula 防止导出的用户输入在 Excel 打开 CSV 时被当作公式执行。
// 单元格以 =、+、-、@（或前导空白后跟这些字符）及制表/回车/换行开头时，前置单引号转为文本。
func neutralizeCSVFormula(value string) string {
	if value == "" {
		return value
	}
	switch value[0] {
	case '\t', '\r', '\n':
		return "'" + value
	}
	trimmed := strings.TrimLeft(value, " \t\r\n")
	if trimmed == "" {
		return value
	}
	switch trimmed[0] {
	case '=', '+', '-', '@':
		return "'" + value
	}
	return value
}

func (w *csvLedgerFileWriter) Complete() error {
	if w == nil || w.closed {
		return nil
	}
	w.writer.Flush()
	if err := w.writer.Error(); err != nil {
		w.Abort()
		return err
	}
	if err := w.buffer.Flush(); err != nil {
		w.Abort()
		return err
	}
	if err := w.file.Close(); err != nil {
		w.closed = true
		_ = os.Remove(w.tmpPath)
		return err
	}
	w.closed = true
	return nil
}

func (w *csvLedgerFileWriter) Abort() {
	if w == nil {
		return
	}
	if !w.closed {
		_ = w.file.Close()
		w.closed = true
	}
	_ = os.Remove(w.tmpPath)
}

type xlsxLedgerFileWriter struct {
	file     *excelize.File
	stream   *excelize.StreamWriter
	row      int
	cells    []any
	closed   bool
	tmpPath  string
	finalErr error
}

func newXLSXLedgerFileWriter(tmpPath string, headers []string) (*xlsxLedgerFileWriter, error) {
	file := excelize.NewFile()
	if err := file.SetSheetName("Sheet1", exportSheetName); err != nil {
		_ = file.Close()
		return nil, err
	}
	stream, err := file.NewStreamWriter(exportSheetName)
	if err != nil {
		_ = file.Close()
		return nil, err
	}
	headerValues := make([]any, len(headers))
	for i, header := range headers {
		headerValues[i] = header
	}
	if err := stream.SetRow("A1", headerValues); err != nil {
		_ = file.Close()
		return nil, err
	}
	return &xlsxLedgerFileWriter{
		file:    file,
		stream:  stream,
		row:     1,
		cells:   make([]any, len(headers)),
		tmpPath: tmpPath,
	}, nil
}

func (w *xlsxLedgerFileWriter) WriteRow(values []string) error {
	w.row++
	if len(w.cells) < len(values) {
		w.cells = make([]any, len(values))
	}
	for i, value := range values {
		w.cells[i] = value
	}
	cell, err := excelize.CoordinatesToCellName(1, w.row)
	if err != nil {
		return err
	}
	return w.stream.SetRow(cell, w.cells[:len(values)])
}

func (w *xlsxLedgerFileWriter) Complete() error {
	if w == nil || w.closed {
		return nil
	}
	if err := w.stream.Flush(); err != nil {
		w.Abort()
		return err
	}
	if err := w.file.SaveAs(w.tmpPath); err != nil {
		w.Abort()
		return err
	}
	if err := w.file.Close(); err != nil {
		w.closed = true
		_ = os.Remove(w.tmpPath)
		return err
	}
	w.closed = true
	return nil
}

func (w *xlsxLedgerFileWriter) Abort() {
	if w == nil {
		return
	}
	if !w.closed && w.file != nil {
		_ = w.file.Close()
		w.closed = true
	}
	_ = os.Remove(w.tmpPath)
}

func newLedgerFileWriter(format, tmpPath string, headers []string) (ledgerFileWriter, error) {
	switch format {
	case "xlsx":
		return newXLSXLedgerFileWriter(tmpPath, headers)
	case "csv":
		return newCSVLedgerFileWriter(tmpPath, headers)
	default:
		return nil, errors.New("不支持的导出格式: " + strconv.Quote(format))
	}
}

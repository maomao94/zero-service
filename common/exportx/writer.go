package exportx

import (
	"bufio"
	"encoding/csv"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/go-openapi/swag/pools"
	"github.com/xuri/excelize/v2"
)

const (
	SheetName = "台账"
)

const (
	FormatCSV  = "csv"
	FormatXLSX = "xlsx"
)

var (
	csvRowPool   = pools.New[rowCells[string]]()
	xlsxCellPool = pools.New[rowCells[any]]()
)

// rowCells 实现 pools.Resettable，使泛型池在借出/归还时自动清零元素并截回长度 0。
type rowCells[T any] []T

func (c *rowCells[T]) Reset() {
	if c == nil {
		return
	}
	clear(*c)
	*c = (*c)[:0]
}

// borrowRow 从泛型池借用指定长度的行切片；旧元素已由 rowCells.Reset 清零。
func borrowRow[T any](pool *pools.Pool[rowCells[T]], size int) *rowCells[T] {
	holder := pool.Borrow()
	cells := *holder
	if cap(cells) < size {
		cells = make(rowCells[T], size)
	} else {
		cells = cells[:size]
	}
	*holder = cells
	return holder
}

// Writer 流式写入导出文件；所有行写完调用 Complete 落盘，Close 幂等释放资源并清理临时文件。
// 正常完成后调用方需在 Close 前将临时文件发布到最终路径。
type Writer interface {
	Write(values []string) error
	Complete() error
	Close() error
}

// Cell 强类型单元格，供需要数字、日期、公式或样式的导出格式使用。
type Cell struct {
	Value   any
	StyleID int
	Formula string
}

// CellWriter 可选扩展能力：按强类型单元格写入一行。
type CellWriter interface {
	WriteCells(values []Cell) error
}

// StyleRegistrar 可选扩展能力：注册 XLSX 单元格样式并返回 StyleID。
type StyleRegistrar interface {
	NewStyle(style *excelize.Style) (int, error)
}

// Options 写入器格式扩展配置，通过 Option 按需覆盖默认值。
type Options struct {
	SheetName         string
	CSVComma          rune
	CSVBOM            bool
	NeutralizeFormula bool
}

// Option 自定义写入器行为。
type Option func(*Options)

func defaultOptions() Options {
	return Options{
		SheetName:         SheetName,
		CSVComma:          ',',
		CSVBOM:            true,
		NeutralizeFormula: true,
	}
}

// WithSheetName 设置 XLSX 工作表名称；空名称回退默认值。
func WithSheetName(name string) Option {
	return func(options *Options) {
		if trimmed := strings.TrimSpace(name); trimmed != "" {
			options.SheetName = trimmed
		}
	}
}

// WithCSVComma 设置 CSV 分隔符，默认逗号。
func WithCSVComma(comma rune) Option {
	return func(options *Options) {
		options.CSVComma = comma
	}
}

// WithCSVBOM 控制 CSV 是否写入 UTF-8 BOM，默认开启。
func WithCSVBOM(enabled bool) Option {
	return func(options *Options) {
		options.CSVBOM = enabled
	}
}

// WithFormulaNeutralization 控制 CSV 是否对公式前缀做单引号转义，默认开启。
func WithFormulaNeutralization(enabled bool) Option {
	return func(options *Options) {
		options.NeutralizeFormula = enabled
	}
}

type csvWriter struct {
	file              *os.File
	buffer            *bufio.Writer
	writer            *csv.Writer
	closed            bool
	neutralizeFormula bool
	tmpPath           string
}

var (
	_ Writer         = (*csvWriter)(nil)
	_ CellWriter     = (*csvWriter)(nil)
	_ Writer         = (*xlsxWriter)(nil)
	_ CellWriter     = (*xlsxWriter)(nil)
	_ StyleRegistrar = (*xlsxWriter)(nil)
)

func newCSVWriter(tmpPath string, headers []string, options Options) (*csvWriter, error) {
	file, err := os.OpenFile(tmpPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return nil, err
	}
	buffer := bufio.NewWriterSize(file, 128*1024)
	// 可选写入 UTF-8 BOM，保证 Excel 直接打开 CSV 中文不乱码；导入侧会自动去除 BOM。
	if options.CSVBOM {
		if _, err := buffer.WriteString("\xEF\xBB\xBF"); err != nil {
			_ = file.Close()
			_ = os.Remove(tmpPath)
			return nil, err
		}
	}
	writer := csv.NewWriter(buffer)
	writer.Comma = options.CSVComma
	if err := writer.Write(headers); err != nil {
		_ = file.Close()
		_ = os.Remove(tmpPath)
		return nil, err
	}
	return &csvWriter{
		file:              file,
		buffer:            buffer,
		writer:            writer,
		neutralizeFormula: options.NeutralizeFormula,
		tmpPath:           tmpPath,
	}, nil
}

func (w *csvWriter) Write(values []string) error {
	holder := borrowRow(csvRowPool, len(values))
	record := *holder
	for i, value := range values {
		record[i] = w.neutralizeCSVValue(value)
	}
	err := w.writer.Write(record)
	csvRowPool.Redeem(holder)
	return err
}

func (w *csvWriter) WriteCells(values []Cell) error {
	holder := borrowRow(csvRowPool, len(values))
	record := *holder
	for i, cell := range values {
		record[i] = w.neutralizeCSVValue(cellText(cell.Value))
	}
	err := w.writer.Write(record)
	csvRowPool.Redeem(holder)
	return err
}

func (w *csvWriter) neutralizeCSVValue(value string) string {
	if !w.neutralizeFormula {
		return value
	}
	return neutralizeCSVFormula(value)
}

func cellText(value any) string {
	switch typed := value.(type) {
	case nil:
		return ""
	case string:
		return typed
	case []byte:
		return string(typed)
	case fmt.Stringer:
		return typed.String()
	default:
		return fmt.Sprint(typed)
	}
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

func (w *csvWriter) Complete() error {
	if w == nil || w.closed {
		return nil
	}
	w.writer.Flush()
	if err := w.writer.Error(); err != nil {
		_ = w.Close()
		return err
	}
	if err := w.buffer.Flush(); err != nil {
		_ = w.Close()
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

func (w *csvWriter) Close() error {
	if w == nil {
		return nil
	}
	var closeErr error
	if !w.closed {
		w.closed = true
		if w.file != nil {
			closeErr = w.file.Close()
		}
	}
	_ = os.Remove(w.tmpPath)
	return closeErr
}

type xlsxWriter struct {
	file    *excelize.File
	stream  *excelize.StreamWriter
	row     int
	closed  bool
	tmpPath string
}

func newXLSXWriter(tmpPath string, headers []string, options Options) (*xlsxWriter, error) {
	file := excelize.NewFile()
	sheetName := options.SheetName
	if sheetName == "" {
		sheetName = SheetName
	}
	if err := file.SetSheetName("Sheet1", sheetName); err != nil {
		_ = file.Close()
		return nil, err
	}
	stream, err := file.NewStreamWriter(sheetName)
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
	return &xlsxWriter{
		file:    file,
		stream:  stream,
		row:     1,
		tmpPath: tmpPath,
	}, nil
}

func (w *xlsxWriter) Write(values []string) error {
	holder := borrowRow(xlsxCellPool, len(values))
	cells := *holder
	for i, value := range values {
		cells[i] = value
	}
	err := w.writeRow(cells)
	xlsxCellPool.Redeem(holder)
	return err
}

func (w *xlsxWriter) WriteCells(values []Cell) error {
	holder := borrowRow(xlsxCellPool, len(values))
	cells := *holder
	for i, cell := range values {
		if cell.StyleID != 0 || cell.Formula != "" {
			cells[i] = &excelize.Cell{StyleID: cell.StyleID, Formula: cell.Formula, Value: cell.Value}
			continue
		}
		cells[i] = cell.Value
	}
	err := w.writeRow(cells)
	xlsxCellPool.Redeem(holder)
	return err
}

func (w *xlsxWriter) writeRow(cells []any) error {
	w.row++
	axis, err := excelize.CoordinatesToCellName(1, w.row)
	if err != nil {
		return err
	}
	return w.stream.SetRow(axis, cells)
}

func (w *xlsxWriter) NewStyle(style *excelize.Style) (int, error) {
	return w.file.NewStyle(style)
}

func (w *xlsxWriter) Complete() error {
	if w == nil || w.closed {
		return nil
	}
	if err := w.stream.Flush(); err != nil {
		_ = w.Close()
		return err
	}
	if err := w.file.SaveAs(w.tmpPath); err != nil {
		_ = w.Close()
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

func (w *xlsxWriter) Close() error {
	if w == nil {
		return nil
	}
	var closeErr error
	if !w.closed {
		w.closed = true
		if w.file != nil {
			closeErr = w.file.Close()
		}
	}
	_ = os.Remove(w.tmpPath)
	return closeErr
}

// NewWriter 按导出格式创建流式写入器，可通过 Option 开启格式扩展能力。
func NewWriter(format, tmpPath string, headers []string, opts ...Option) (Writer, error) {
	options := defaultOptions()
	for _, opt := range opts {
		if opt != nil {
			opt(&options)
		}
	}
	switch format {
	case FormatXLSX:
		return newXLSXWriter(tmpPath, headers, options)
	case FormatCSV:
		return newCSVWriter(tmpPath, headers, options)
	default:
		return nil, errors.New("不支持的导出格式: " + strconv.Quote(format))
	}
}

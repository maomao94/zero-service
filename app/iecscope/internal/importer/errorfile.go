package importer

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"zero-service/app/iecscope/internal/config"
	"zero-service/common/carbonx"
	"zero-service/common/filex"
	"zero-service/model"

	"github.com/xuri/excelize/v2"
)

const importErrorSheetName = "错误数据"

// importErrorWriter 按事件流式写入问题明细 XLSX；无问题行时不生成文件。
type importErrorWriter struct {
	rootPath  string
	relPath   string
	headers   []string
	file      *excelize.File
	stream    *excelize.StreamWriter
	row       int
	hasIssues bool
	closed    bool
	savedPath string
}

func newImportErrorWriter(cfg config.ImportConfig, ledgerType, taskID, appID string) (*importErrorWriter, error) {
	var specs []ledgerColumnSpec
	switch ledgerType {
	case model.ImportLedgerTypeDevice:
		specs = deviceLedgerColumns
	case model.ImportLedgerTypePoint:
		specs = pointLedgerColumns
	default:
		return nil, fmt.Errorf("不支持的台账类型: %s", ledgerType)
	}
	pathParts := make([]string, 0, 4)
	if owner := strings.TrimSpace(appID); owner != "" {
		pathParts = append(pathParts, owner)
	}
	pathParts = append(pathParts, cfg.EffectiveErrorFilePathPrefix(), carbonx.NowDateCompact(), taskID+"-error.xlsx")
	relPath, err := filex.JoinStoredPath(pathParts...)
	if err != nil {
		return nil, err
	}
	if _, _, err := filex.ResolveStoredPath(cfg.EffectiveErrorFileRootPath(), relPath); err != nil {
		return nil, err
	}
	headers := append([]string{"行号"}, ledgerColumnDisplays(specs)...)
	headers = append(headers, "错误原因")
	return &importErrorWriter{
		rootPath: cfg.EffectiveErrorFileRootPath(),
		relPath:  relPath,
		headers:  headers,
	}, nil
}

func (w *importErrorWriter) init() error {
	if w.file != nil {
		return nil
	}
	file := excelize.NewFile()
	if err := file.SetSheetName("Sheet1", importErrorSheetName); err != nil {
		_ = file.Close()
		return err
	}
	stream, err := file.NewStreamWriter(importErrorSheetName)
	if err != nil {
		_ = file.Close()
		return err
	}
	headerValues := make([]any, len(w.headers))
	for i, header := range w.headers {
		headerValues[i] = header
	}
	if err := stream.SetRow("A1", headerValues); err != nil {
		_ = file.Close()
		return err
	}
	w.file = file
	w.stream = stream
	w.row = 1
	return nil
}

func (w *importErrorWriter) WriteIssue(issue model.ImportIssue) error {
	if w == nil {
		return nil
	}
	if err := w.init(); err != nil {
		return err
	}
	w.row++
	values := make([]any, len(w.headers))
	values[0] = issue.RowNumber
	fieldCount := len(w.headers) - 2
	for i := 0; i < fieldCount; i++ {
		if i < len(issue.Values) {
			values[i+1] = issue.Values[i]
		} else {
			values[i+1] = ""
		}
	}
	values[len(values)-1] = issue.Reason
	cell, err := excelize.CoordinatesToCellName(1, w.row)
	if err != nil {
		return err
	}
	if err := w.stream.SetRow(cell, values); err != nil {
		return err
	}
	w.hasIssues = true
	return nil
}

func (w *importErrorWriter) Complete() (string, error) {
	if w == nil || !w.hasIssues {
		w.Discard()
		return "", nil
	}
	if err := w.stream.Flush(); err != nil {
		w.Discard()
		return "", err
	}
	_, fullPath, err := filex.ResolveStoredPath(w.rootPath, w.relPath)
	if err != nil {
		w.Discard()
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(fullPath), 0o755); err != nil {
		w.Discard()
		return "", err
	}
	if err := w.file.SaveAs(fullPath); err != nil {
		w.Discard()
		_ = os.Remove(fullPath)
		return "", err
	}
	_ = os.Chmod(fullPath, 0o644)
	_ = w.file.Close()
	w.savedPath = fullPath
	w.closed = true
	return w.relPath, nil
}

func (w *importErrorWriter) Discard() {
	if w == nil {
		return
	}
	if w.file != nil && !w.closed {
		_ = w.file.Close()
	}
	if w.savedPath != "" {
		_ = os.Remove(w.savedPath)
		w.savedPath = ""
	}
	w.closed = true
}

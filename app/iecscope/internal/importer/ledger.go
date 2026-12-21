package importer

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"zero-service/common/iec104/util"
	"zero-service/model"
)

type ledgerColumnSpec struct {
	field    string
	display  string
	required bool
	aliases  []string
}

var deviceLedgerColumns = []ledgerColumnSpec{
	{field: "station", display: "场站", required: true, aliases: []string{"场站", "站点", "station", "stationId", "station_id"}},
	{field: "deviceId", display: "设备ID", required: true, aliases: []string{"设备ID", "设备编号", "deviceId", "device_id"}},
	{field: "deviceName", display: "设备名称", required: true, aliases: []string{"设备名称", "设备名", "deviceName", "device_name"}},
	{field: "deptCode", display: "机构编码", aliases: []string{"机构编码", "机构代码", "deptCode", "dept_code"}},
}

var pointLedgerColumns = []ledgerColumnSpec{
	{field: "station", display: "场站", required: true, aliases: []string{"场站", "站点", "station", "stationId", "station_id"}},
	{field: "linkKey", display: "装置业务键", required: true, aliases: []string{"装置业务键", "链路业务键", "装置键", "linkKey", "link_key"}},
	{field: "host", display: "从站IP", required: true, aliases: []string{"从站IP", "从站地址", "IP", "host"}},
	{field: "port", display: "端口", required: true, aliases: []string{"端口", "port"}},
	{field: "coa", display: "COA", required: true, aliases: []string{"COA", "公共地址", "coa"}},
	{field: "ioa", display: "IOA", required: true, aliases: []string{"IOA", "信息对象地址", "ioa"}},
	{field: "deviceId", display: "设备ID", aliases: []string{"设备ID", "设备编号", "deviceId", "device_id"}},
	{field: "pointName", display: "点位名称", aliases: []string{"点位名称", "点位名", "pointName", "point_name"}},
	{field: "businessType", display: "业务类型编码", aliases: []string{"业务类型编码", "业务类型", "businessType", "business_type"}},
	{field: "pointType", display: "点位类型", aliases: []string{"点位类型", "pointType", "point_type"}},
	{field: "enablePush", display: "允许推送", aliases: []string{"允许推送", "enablePush", "enable_push"}},
	{field: "description", display: "备注", aliases: []string{"备注", "description"}},
	{field: "ext1", display: "扩展1", aliases: []string{"扩展1", "ext1", "ext_1"}},
	{field: "ext2", display: "扩展2", aliases: []string{"扩展2", "ext2", "ext_2"}},
	{field: "ext3", display: "扩展3", aliases: []string{"扩展3", "ext3", "ext_3"}},
	{field: "ext4", display: "扩展4", aliases: []string{"扩展4", "ext4", "ext_4"}},
	{field: "ext5", display: "扩展5", aliases: []string{"扩展5", "ext5", "ext_5"}},
	{field: "deptCode", display: "机构编码", aliases: []string{"机构编码", "机构代码", "deptCode", "dept_code"}},
}

// ScanDeviceLedger 流式解析设备表台账（内存字节辅助入口）；单行校验失败交给 reject 跳过，文件结构错误返回 error。
func ScanDeviceLedger(fileName string, data []byte, maxRows int, emit func(model.DeviceImportRow) error, reject func(model.ImportIssue) error) error {
	return scanLedgerRows(fileName, data, maxRows, deviceLedgerColumns, parseDeviceLedgerRow, emit, reject)
}

// ScanDeviceLedgerFile 以文件流方式解析设备表台账，不将整个文件读入内存。
func ScanDeviceLedgerFile(fileName, filePath string, maxRows int, emit func(model.DeviceImportRow) error, reject func(model.ImportIssue) error) error {
	return scanLedgerRowsWithSource(func(emitRow func(ledgerSheetRow) error) error {
		return iterateLedgerSheetFile(filePath, fileName, emitRow)
	}, maxRows, deviceLedgerColumns, parseDeviceLedgerRow, emit, reject)
}

// ScanPointLedger 流式解析点表台账（内存字节辅助入口）；单行校验失败交给 reject 跳过，文件结构错误返回 error。
func ScanPointLedger(fileName string, data []byte, maxRows int, emit func(model.PointImportRow) error, reject func(model.ImportIssue) error) error {
	return scanLedgerRows(fileName, data, maxRows, pointLedgerColumns, parsePointLedgerRow, emit, reject)
}

// ScanPointLedgerFile 以文件流方式解析点表台账，不将整个文件读入内存。
func ScanPointLedgerFile(fileName, filePath string, maxRows int, emit func(model.PointImportRow) error, reject func(model.ImportIssue) error) error {
	return scanLedgerRowsWithSource(func(emitRow func(ledgerSheetRow) error) error {
		return iterateLedgerSheetFile(filePath, fileName, emitRow)
	}, maxRows, pointLedgerColumns, parsePointLedgerRow, emit, reject)
}

// ParseDeviceLedger 解析设备表台账为去重后的切片（测试/辅助路径）；重复业务键最后一行生效并计入 skipped。
func ParseDeviceLedger(fileName string, data []byte, maxRows int) ([]model.DeviceImportRow, int64, error) {
	rows := make([]model.DeviceImportRow, 0)
	indexByKey := make(map[string]int)
	var skipped int64
	if err := ScanDeviceLedger(fileName, data, maxRows, func(row model.DeviceImportRow) error {
		key := row.Station + "\x00" + row.DeviceID
		if idx, ok := indexByKey[key]; ok {
			rows[idx] = row
			skipped++
			return nil
		}
		indexByKey[key] = len(rows)
		rows = append(rows, row)
		return nil
	}, func(issue model.ImportIssue) error {
		return errors.New(issue.Reason)
	}); err != nil {
		return nil, 0, err
	}
	return rows, skipped, nil
}

// ParsePointLedger 解析点表台账为去重后的切片（测试/辅助路径）；重复业务键最后一行生效并计入 skipped。
func ParsePointLedger(fileName string, data []byte, maxRows int) ([]model.PointImportRow, int64, error) {
	rows := make([]model.PointImportRow, 0)
	indexByKey := make(map[string]int)
	var skipped int64
	if err := ScanPointLedger(fileName, data, maxRows, func(row model.PointImportRow) error {
		key := fmt.Sprintf("%s\x00%d\x00%d", row.LinkID, row.Coa, row.Ioa)
		if idx, ok := indexByKey[key]; ok {
			rows[idx] = row
			skipped++
			return nil
		}
		indexByKey[key] = len(rows)
		rows = append(rows, row)
		return nil
	}, func(issue model.ImportIssue) error {
		return errors.New(issue.Reason)
	}); err != nil {
		return nil, 0, err
	}
	return rows, skipped, nil
}

func scanLedgerRows[T any](
	fileName string,
	data []byte,
	maxRows int,
	specs []ledgerColumnSpec,
	parse func(ledgerSheetRow, map[string]int) (T, error),
	emit func(T) error,
	reject func(model.ImportIssue) error,
) error {
	return scanLedgerRowsWithSource(func(emitRow func(ledgerSheetRow) error) error {
		return iterateLedgerSheet(data, fileName, emitRow)
	}, maxRows, specs, parse, emit, reject)
}

func scanLedgerRowsWithSource[T any](
	iterate func(emit func(ledgerSheetRow) error) error,
	maxRows int,
	specs []ledgerColumnSpec,
	parse func(ledgerSheetRow, map[string]int) (T, error),
	emit func(T) error,
	reject func(model.ImportIssue) error,
) error {
	aliasToField := buildHeaderAliasMap(specs)
	var (
		headerFound  bool
		headers      map[string]int
		firstMissing []string
		scanned      int
		dataCount    int
	)
	err := iterate(func(row ledgerSheetRow) error {
		if !headerFound {
			columns := matchHeaderColumns(row, aliasToField)
			missing := missingRequiredColumns(columns, specs)
			if len(missing) == 0 {
				headerFound = true
				headers = columns
				return nil
			}
			if firstMissing == nil {
				firstMissing = missing
			}
			scanned++
			if scanned >= maxHeaderScanRows {
				return fmt.Errorf("未找到有效表头，缺少必需列：%s", strings.Join(firstMissing, "、"))
			}
			return nil
		}
		dataCount++
		if maxRows > 0 && dataCount > maxRows {
			return fmt.Errorf("台账数据超过最大行数限制（%d 行）", maxRows)
		}
		value, parseErr := parse(row, headers)
		if parseErr != nil {
			if reject == nil {
				return parseErr
			}
			return reject(model.ImportIssue{
				RowNumber: row.Number,
				Values:    canonicalLedgerValues(row, headers, specs),
				Reason:    parseErr.Error(),
			})
		}
		return emit(value)
	})
	if err != nil {
		return err
	}
	if !headerFound {
		if firstMissing == nil {
			firstMissing = missingRequiredColumns(nil, specs)
		}
		return fmt.Errorf("未找到有效表头，缺少必需列：%s", strings.Join(firstMissing, "、"))
	}
	if dataCount == 0 {
		return errors.New("台账文件没有有效数据行")
	}
	return nil
}

func parseDeviceLedgerRow(sheetRow ledgerSheetRow, headers map[string]int) (model.DeviceImportRow, error) {
	rowNumber := sheetRow.Number
	station := strings.TrimSpace(cellValue(sheetRow, headers, "station"))
	deviceID := strings.TrimSpace(cellValue(sheetRow, headers, "deviceId"))
	deviceName := strings.TrimSpace(cellValue(sheetRow, headers, "deviceName"))
	deptCode := strings.TrimSpace(cellValue(sheetRow, headers, "deptCode"))

	if err := validateTopicCell(rowNumber, "场站", station, util.StationMaxBytes); err != nil {
		return model.DeviceImportRow{}, err
	}
	if deviceID == "" {
		return model.DeviceImportRow{}, rowError(rowNumber, "设备ID 不能为空")
	}
	if deviceID == util.Unassigned {
		return model.DeviceImportRow{}, rowError(rowNumber, "设备ID 不能使用保留值 %s", util.Unassigned)
	}
	if err := validateTopicCell(rowNumber, "设备ID", deviceID, util.DeviceIDMaxBytes); err != nil {
		return model.DeviceImportRow{}, err
	}
	if deviceName == "" {
		return model.DeviceImportRow{}, rowError(rowNumber, "设备名称不能为空")
	}
	if err := validateTextCell(rowNumber, "设备名称", deviceName, 128); err != nil {
		return model.DeviceImportRow{}, err
	}
	if err := validateTextCell(rowNumber, "机构编码", deptCode, 64); err != nil {
		return model.DeviceImportRow{}, err
	}
	return model.DeviceImportRow{
		RowNumber:  rowNumber,
		RawValues:  canonicalLedgerValues(sheetRow, headers, deviceLedgerColumns),
		Station:    station,
		DeviceID:   deviceID,
		DeviceName: deviceName,
		DeptCode:   deptCode,
	}, nil
}

func parsePointLedgerRow(sheetRow ledgerSheetRow, headers map[string]int) (model.PointImportRow, error) {
	rowNumber := sheetRow.Number
	station := strings.TrimSpace(cellValue(sheetRow, headers, "station"))
	linkKey := strings.TrimSpace(cellValue(sheetRow, headers, "linkKey"))
	host := strings.TrimSpace(cellValue(sheetRow, headers, "host"))
	deviceID := strings.TrimSpace(cellValue(sheetRow, headers, "deviceId"))
	pointName := strings.TrimSpace(cellValue(sheetRow, headers, "pointName"))
	businessType := strings.TrimSpace(cellValue(sheetRow, headers, "businessType"))
	description := strings.TrimSpace(cellValue(sheetRow, headers, "description"))
	deptCode := strings.TrimSpace(cellValue(sheetRow, headers, "deptCode"))
	exts := []string{
		strings.TrimSpace(cellValue(sheetRow, headers, "ext1")),
		strings.TrimSpace(cellValue(sheetRow, headers, "ext2")),
		strings.TrimSpace(cellValue(sheetRow, headers, "ext3")),
		strings.TrimSpace(cellValue(sheetRow, headers, "ext4")),
		strings.TrimSpace(cellValue(sheetRow, headers, "ext5")),
	}

	if err := validateTopicCell(rowNumber, "场站", station, util.StationMaxBytes); err != nil {
		return model.PointImportRow{}, err
	}
	if linkKey == "" {
		return model.PointImportRow{}, rowError(rowNumber, "装置业务键不能为空")
	}
	if !util.ValidLinkKey(linkKey) {
		return model.PointImportRow{}, rowError(rowNumber, "装置业务键仅允许 1~%d 位字母、数字、下划线或连字符", util.LinkKeyMaxBytes)
	}
	linkID := util.LinkIDFromKey(linkKey)
	if linkID == "" {
		return model.PointImportRow{}, rowError(rowNumber, "装置业务键不合法")
	}
	if host == "" {
		return model.PointImportRow{}, rowError(rowNumber, "从站IP 不能为空")
	}
	if !utf8.ValidString(host) || len(host) > util.HostMaxBytes {
		return model.PointImportRow{}, rowError(rowNumber, "从站IP 长度不能超过 %d 字节", util.HostMaxBytes)
	}
	port, err := parseRequiredInt(cellValue(sheetRow, headers, "port"), "端口")
	if err != nil {
		return model.PointImportRow{}, rowError(rowNumber, "%v", err)
	}
	if port < 1 || port > 65535 {
		return model.PointImportRow{}, rowError(rowNumber, "端口超出范围 [1, 65535]: %d", port)
	}
	coa, err := parseRequiredInt(cellValue(sheetRow, headers, "coa"), "COA")
	if err != nil {
		return model.PointImportRow{}, rowError(rowNumber, "%v", err)
	}
	if coa < 1 || coa > 65535 {
		return model.PointImportRow{}, rowError(rowNumber, "COA 超出范围 [1, 65535]: %d", coa)
	}
	ioa, err := parseRequiredInt(cellValue(sheetRow, headers, "ioa"), "IOA")
	if err != nil {
		return model.PointImportRow{}, rowError(rowNumber, "%v", err)
	}
	if ioa < 0 || ioa > 0xFFFFFF {
		return model.PointImportRow{}, rowError(rowNumber, "IOA 超出范围 [0, 16777215]: %d", ioa)
	}
	pointID := util.PointID(linkID, uint32(coa), int64(ioa))
	if pointID == "" {
		return model.PointImportRow{}, rowError(rowNumber, "无法生成 pointId，请检查装置业务键、COA 与 IOA")
	}

	if deviceID == "" {
		deviceID = util.Unassigned
	}
	if deviceID != util.Unassigned {
		if err := validateTopicCell(rowNumber, "设备ID", deviceID, util.DeviceIDMaxBytes); err != nil {
			return model.PointImportRow{}, err
		}
	}
	if businessType == "" {
		businessType = util.Unassigned
	}
	if err := validateTextCell(rowNumber, "业务类型编码", businessType, util.BusinessTypeMaxBytes); err != nil {
		return model.PointImportRow{}, err
	}
	if err := validateTextCell(rowNumber, "点位名称", pointName, 128); err != nil {
		return model.PointImportRow{}, err
	}
	if err := validateTextCell(rowNumber, "备注", description, 256); err != nil {
		return model.PointImportRow{}, err
	}
	if err := validateTextCell(rowNumber, "机构编码", deptCode, 64); err != nil {
		return model.PointImportRow{}, err
	}
	for i, ext := range exts {
		if err := validateTextCell(rowNumber, fmt.Sprintf("扩展%d", i+1), ext, 64); err != nil {
			return model.PointImportRow{}, err
		}
	}

	pointType, err := parsePointTypeCell(cellValue(sheetRow, headers, "pointType"))
	if err != nil {
		return model.PointImportRow{}, rowError(rowNumber, "%v", err)
	}
	enablePush, err := parseEnablePushCell(cellValue(sheetRow, headers, "enablePush"))
	if err != nil {
		return model.PointImportRow{}, rowError(rowNumber, "%v", err)
	}
	return model.PointImportRow{
		RowNumber:    rowNumber,
		RawValues:    canonicalLedgerValues(sheetRow, headers, pointLedgerColumns),
		Station:      station,
		LinkKey:      linkKey,
		LinkID:       linkID,
		Host:         host,
		Port:         port,
		Coa:          coa,
		Ioa:          ioa,
		PointID:      pointID,
		DeviceID:     deviceID,
		PointName:    pointName,
		BusinessType: businessType,
		PointType:    pointType,
		EnablePush:   enablePush,
		Description:  description,
		Ext1:         exts[0],
		Ext2:         exts[1],
		Ext3:         exts[2],
		Ext4:         exts[3],
		Ext5:         exts[4],
		DeptCode:     deptCode,
	}, nil
}

func canonicalLedgerValues(row ledgerSheetRow, headers map[string]int, specs []ledgerColumnSpec) []string {
	values := make([]string, len(specs))
	for i, spec := range specs {
		values[i] = cellValue(row, headers, spec.field)
	}
	return values
}

func ledgerColumnDisplays(specs []ledgerColumnSpec) []string {
	out := make([]string, len(specs))
	for i, spec := range specs {
		out[i] = spec.display
	}
	return out
}

// DeviceLedgerHeaders 返回设备表台账模板列头（导入/导出共用）。
func DeviceLedgerHeaders() []string {
	return ledgerColumnDisplays(deviceLedgerColumns)
}

// PointLedgerHeaders 返回点表台账模板列头（导入/导出共用）。
func PointLedgerHeaders() []string {
	return ledgerColumnDisplays(pointLedgerColumns)
}

func locateHeader(rows []ledgerSheetRow, specs []ledgerColumnSpec) (int, map[string]int, error) {
	aliasToField := buildHeaderAliasMap(specs)
	var firstMissing []string
	scanned := 0
	for i, row := range rows {
		columns := matchHeaderColumns(row, aliasToField)
		missing := missingRequiredColumns(columns, specs)
		if len(missing) == 0 {
			return i, columns, nil
		}
		if firstMissing == nil {
			firstMissing = missing
		}
		scanned++
		if scanned >= maxHeaderScanRows {
			break
		}
	}
	if firstMissing == nil {
		firstMissing = missingRequiredColumns(nil, specs)
	}
	return -1, nil, fmt.Errorf("未找到有效表头，缺少必需列：%s", strings.Join(firstMissing, "、"))
}

func buildHeaderAliasMap(specs []ledgerColumnSpec) map[string]string {
	aliasToField := make(map[string]string)
	for _, spec := range specs {
		for _, alias := range spec.aliases {
			if normalized := normalizeHeader(alias); normalized != "" {
				aliasToField[normalized] = spec.field
			}
		}
	}
	return aliasToField
}

func matchHeaderColumns(row ledgerSheetRow, aliasToField map[string]string) map[string]int {
	columns := make(map[string]int)
	for col, raw := range row.Cells {
		normalized := normalizeHeader(raw)
		if normalized == "" {
			continue
		}
		field, ok := aliasToField[normalized]
		if !ok {
			continue
		}
		if _, exists := columns[field]; !exists {
			columns[field] = col
		}
	}
	return columns
}

func missingRequiredColumns(columns map[string]int, specs []ledgerColumnSpec) []string {
	var missing []string
	for _, spec := range specs {
		if !spec.required {
			continue
		}
		if _, ok := columns[spec.field]; !ok {
			missing = append(missing, spec.display)
		}
	}
	return missing
}

func normalizeHeader(value string) string {
	value = strings.TrimPrefix(strings.TrimSpace(value), "\ufeff")
	value = strings.ToLower(value)
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) || strings.ContainsRune("_-()（）:：*＊", r) {
			return -1
		}
		return r
	}, value)
}

func cellValue(row ledgerSheetRow, headers map[string]int, field string) string {
	idx, ok := headers[field]
	if !ok || idx < 0 || idx >= len(row.Cells) {
		return ""
	}
	return strings.TrimSpace(row.Cells[idx])
}

func validateTopicCell(rowNumber int, field, value string, maxBytes int) error {
	if value == "" {
		return rowError(rowNumber, "%s不能为空", field)
	}
	if err := util.ValidateTopicSegment(field, value, maxBytes); err != nil {
		return rowError(rowNumber, "%v", err)
	}
	return nil
}

func validateTextCell(rowNumber int, field, value string, maxRunes int) error {
	if value == "" {
		return nil
	}
	if !utf8.ValidString(value) {
		return rowError(rowNumber, "%s必须为合法 UTF-8 文本", field)
	}
	if utf8.RuneCountInString(value) > maxRunes {
		return rowError(rowNumber, "%s长度不能超过 %d 个字符", field, maxRunes)
	}
	return nil
}

func parseRequiredInt(raw, field string) (int, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0, fmt.Errorf("%s不能为空", field)
	}
	if value, err := strconv.ParseInt(raw, 10, 64); err == nil {
		if value < math.MinInt || value > math.MaxInt {
			return 0, fmt.Errorf("%s超出范围: %q", field, raw)
		}
		return int(value), nil
	}
	value, err := strconv.ParseFloat(raw, 64)
	if err != nil || math.IsNaN(value) || math.IsInf(value, 0) || math.Trunc(value) != value ||
		value < math.MinInt32 || value > math.MaxInt32 {
		return 0, fmt.Errorf("%s必须为整数: %q", field, raw)
	}
	return int(value), nil
}

func parsePointTypeCell(raw string) (int, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0, nil
	}
	if value, err := strconv.Atoi(raw); err == nil {
		if value >= 1 && value <= 12 {
			return value, nil
		}
		return 0, fmt.Errorf("点位类型编号超出范围 [1, 12]: %d", value)
	}
	if mapped, ok := pointTypeAlias[normalizeHeader(raw)]; ok {
		return mapped, nil
	}
	return 0, fmt.Errorf("无法识别点位类型 %q", raw)
}

var pointTypeAlias = map[string]int{
	"单点遥信": 1, "单点信息": 1, "singlepoint": 1, "pointtypesinglepoint": 1, "yx": 1,
	"双点遥信": 2, "双点信息": 2, "doublepoint": 2, "pointtypedoublepoint": 2, "yx2": 2,
	"标度化遥测": 3, "标度化遥测值": 3, "measuredvaluescaled": 3, "measuredscaled": 3, "pointtypemeasuredscaled": 3, "yc": 3,
	"归一化遥测": 4, "归一化遥测值": 4, "measuredvaluenormal": 4, "measurednormal": 4, "pointtypemeasurednormal": 4, "ycn": 4,
	"步位置": 5, "步位置信息": 5, "stepposition": 5, "pointtypestepposition": 5, "step": 5,
	"32位状态": 6, "32位比特串": 6, "bitstring32": 6, "pointtypebitstring32": 6, "bit32": 6,
	"短浮点遥测": 7, "短浮点遥测值": 7, "measuredvaluefloat": 7, "measuredfloat": 7, "pointtypemeasuredfloat": 7, "ycf": 7,
	"累计量": 8, "counter": 8, "pointtypecounter": 8, "integratedtotals": 8, "kwh": 8,
	"继电保护事件": 9, "protectionevent": 9, "eventofprotectionequipment": 9, "pointtypeprotectionevent": 9, "evt": 9,
	"继电保护成组启动事件": 10, "成组启动事件": 10, "packedstartevent": 10, "packedstarteventsofprotectionequipment": 10, "pointtypepackedstartevent": 10, "pevt": 10,
	"继电保护成组输出电路": 11, "继电保护成组输出电路信息": 11, "成组输出电路": 11, "packedoutputcircuit": 11, "packedoutputcircuitinfo": 11, "pointtypepackedoutputcircuit": 11, "oci": 11,
	"带变位检出的成组单点": 12, "带变位检出的成组单点信息": 12, "packedsinglepoint": 12, "packedsinglepointwithscd": 12, "pointtypepackedsinglepoint": 12, "scd": 12,
}

func parseEnablePushCell(raw string) (*int, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	value := 0
	switch normalizeHeader(raw) {
	case "1", "true", "yes", "y", "是", "允许", "开启":
		value = 1
	case "0", "false", "no", "n", "否", "不允许", "禁止", "关闭":
		value = 0
	default:
		return nil, fmt.Errorf("允许推送仅支持 1/0、true/false、是/否: %q", raw)
	}
	return &value, nil
}

func rowError(rowNumber int, format string, args ...any) error {
	return fmt.Errorf("第 %d 行：%s", rowNumber, fmt.Sprintf(format, args...))
}

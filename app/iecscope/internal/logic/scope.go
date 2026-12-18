// Package logic 实现 iecscope 的查询、统计与参数校验。
package logic

import (
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"

	"zero-service/app/iecscope/iecscope"
	"zero-service/common/carbonx"
	"zero-service/common/dbx"
	"zero-service/common/errx"
	"zero-service/common/iec104/asdutype"
	"zero-service/common/iec104/rawpoint"
	"zero-service/common/iec104/util"
	"zero-service/common/tsdbx"
	"zero-service/third_party/extproto"

	"github.com/doug-martin/goqu/v9"
	"github.com/duke-git/lancet/v2/convertor"
)

const (
	// maxPointIDs 单次请求允许指定的点位上限。
	maxPointIDs = 200
	// maxDeviceIDs 单次请求允许指定的设备上限。
	maxDeviceIDs = 100
	// maxLinkIDs 单次请求允许指定的装置（链路）上限。
	maxLinkIDs = 100
	// maxBusinessTypes 单次请求允许指定的业务类型上限。
	maxBusinessTypes = 50
	// defaultPageSize / maxPageSize 目录与统计类接口分页默认值与上限。
	defaultPageSize = 200
	maxPageSize     = 1000
	// defaultSeriesPageSize / maxSeriesPageSize 曲线接口分页默认值与上限。
	defaultSeriesPageSize = 2000
	maxSeriesPageSize     = 10000
	// defaultRecordsPageSize / maxRecordsPageSize 原始记录分页默认值与上限。
	defaultRecordsPageSize = 100
	maxRecordsPageSize     = 1000
	// maxRecordsPointIDs 原始记录单次查询允许指定的点位上限。
	maxRecordsPointIDs = 200
	// maxRecordCOTValues / maxCOTValue 原始记录传送原因过滤上限与合法取值范围（0~47）。
	maxRecordCOTValues = 64
	maxCOTValue        = 47
	// defaultEnergyPageSize / maxEnergyPageSize 累计量与模拟量统计分页默认值与上限。
	defaultEnergyPageSize = 500
	maxEnergyPageSize     = 2000
	// defaultActiveWindow 活跃点位默认判定窗口。
	defaultActiveWindow = 5 * time.Minute
	// maxEnergyWindows 统计接口允许的最大窗口数，防止大范围细粒度请求
	// 让 TDengine 一次算出海量窗口并把结果整体拉回内存。
	maxEnergyWindows = 2000
	// maxCountRangeDays 计数统计月/年粒度允许的最大查询天数（约覆盖 10 年）。
	// SQL 已使用自然月/年窗口，不再按天展开；这里只限制查询跨度，
	// 窗口数本身由真实日历窗口计算。
	maxCountRangeDays = 3660
	// maxEnergySamples group_by=POINT 时窗口数 × 点位数的上限。
	maxEnergySamples = 20000

	// maxEnergyOffset 能效统计类接口允许的最大页偏移量，与样本总量上限对齐。
	maxEnergyOffset = maxEnergySamples
	// maxConsumptionPoints 累计量统计非 POINT 分组允许的最大点位数。
	// 累计量无法下推 GROUP BY，所有点位的 点×窗口 行都要拉回 Go 聚合；
	// 500 点 × 2000 窗口 = 100 万行是可接受上限。
	maxConsumptionPoints = 500
	// minDownsampleInterval 曲线降采样允许的最小窗口宽度。
	minDownsampleInterval = time.Second
	// maxDownsampleWindows 曲线降采样允许的最大窗口数。
	maxDownsampleWindows = 10000
)

// pointTypeInfo 一种点位类型与底层稳定表的映射。
type pointTypeInfo struct {
	// pointType 契约中的点位类型。
	pointType iecscope.PointType
	// dataType 协议业务分类。
	dataType asdutype.DataType
	// stable 稳定表名。
	stable string
	// valueColumn 主值列名；未知类型为空。
	valueColumn string
	// valueType 主值类型。
	valueType iecscope.PointValueType
}

var (
	// pointTypeInfos 全部点位类型；顺序与 PointType 枚举一致。
	pointTypeInfos = []pointTypeInfo{
		newPointTypeInfo(iecscope.PointType_POINT_TYPE_SINGLE_POINT, asdutype.SinglePoint),
		newPointTypeInfo(iecscope.PointType_POINT_TYPE_DOUBLE_POINT, asdutype.DoublePoint),
		newPointTypeInfo(iecscope.PointType_POINT_TYPE_MEASURED_SCALED, asdutype.MeasuredValueScaled),
		newPointTypeInfo(iecscope.PointType_POINT_TYPE_MEASURED_NORMAL, asdutype.MeasuredValueNormal),
		newPointTypeInfo(iecscope.PointType_POINT_TYPE_STEP_POSITION, asdutype.StepPosition),
		newPointTypeInfo(iecscope.PointType_POINT_TYPE_BIT_STRING32, asdutype.BitString32),
		newPointTypeInfo(iecscope.PointType_POINT_TYPE_MEASURED_FLOAT, asdutype.MeasuredValueFloat),
		newPointTypeInfo(iecscope.PointType_POINT_TYPE_COUNTER, asdutype.IntegratedTotals),
		newPointTypeInfo(iecscope.PointType_POINT_TYPE_PROTECTION_EVENT, asdutype.EventOfProtectionEquipment),
		newPointTypeInfo(iecscope.PointType_POINT_TYPE_PACKED_START_EVENT, asdutype.PackedStartEventsOfProtectionEquipment),
		newPointTypeInfo(iecscope.PointType_POINT_TYPE_PACKED_OUTPUT_CIRCUIT, asdutype.PackedOutputCircuitInfo),
		newPointTypeInfo(iecscope.PointType_POINT_TYPE_PACKED_SINGLE_POINT, asdutype.PackedSinglePointWithSCD),
	}
	// pointTypeInfoByType 点位类型到映射的索引。
	pointTypeInfoByType = map[iecscope.PointType]pointTypeInfo{}
	// pointTypeInfoByStable 稳定表名到映射的索引。
	pointTypeInfoByStable = map[string]pointTypeInfo{}
	// schemaByStable 稳定表到列结构的索引。
	schemaByStable = map[string]tsdbx.Schema{}
)

func init() {
	for _, info := range pointTypeInfos {
		pointTypeInfoByType[info.pointType] = info
		pointTypeInfoByStable[info.stable] = info
	}
	// UNKNOWN 仅用于历史记录解析时保留 pointType 枚举展示，没有对应超表，不作为可查询类型。
	pointTypeInfoByType[iecscope.PointType_POINT_TYPE_UNKNOWN] = pointTypeInfo{
		pointType: iecscope.PointType_POINT_TYPE_UNKNOWN,
		dataType:  asdutype.UNKNOWN,
	}
	for _, schema := range rawpoint.Schemas() {
		schemaByStable[schema.Stable] = schema
	}
}

// newPointTypeInfo 构造类型映射，失败时直接 panic，属于启动期配置错误。
func newPointTypeInfo(pointType iecscope.PointType, dataType asdutype.DataType) pointTypeInfo {
	stable, valueColumn, ok := rawpoint.Stable(dataType)
	if !ok {
		panic(fmt.Sprintf("iecscope: unsupported point type %v", pointType))
	}
	return pointTypeInfo{
		pointType:   pointType,
		dataType:    dataType,
		stable:      stable,
		valueColumn: valueColumn,
		valueType:   valueTypeOf(pointType),
	}
}

// valueTypeOf 返回点位主值的协议类型。
func valueTypeOf(pointType iecscope.PointType) iecscope.PointValueType {
	switch pointType {
	case iecscope.PointType_POINT_TYPE_SINGLE_POINT:
		return iecscope.PointValueType_POINT_VALUE_TYPE_BOOL
	case iecscope.PointType_POINT_TYPE_MEASURED_FLOAT:
		return iecscope.PointValueType_POINT_VALUE_TYPE_FLOAT
	default:
		return iecscope.PointValueType_POINT_VALUE_TYPE_INT
	}
}

// hasColumn 判断稳定表是否存在指定列。
func (info pointTypeInfo) hasColumn(name string) bool {
	schema, ok := schemaByStable[info.stable]
	if !ok {
		return false
	}
	for _, column := range schema.Columns {
		if column.Name == name {
			return true
		}
	}
	return false
}

// scopeFilter 解析后的业务过滤范围。
type scopeFilter struct {
	// stationID 业务站点标识。
	stationID string
	// linkIDs 装置（链路）标识集合。
	linkIDs []string
	// pointIDs 点位集合。
	pointIDs []string
	// deviceIDs 业务设备标识集合。
	deviceIDs []string
	// businessTypes 业务类型编码多选。
	businessTypes []string
}

// parseScope 校验并解析业务过滤范围。
func parseScope(scope *iecscope.Scope) (scopeFilter, error) {
	filter := scopeFilter{}
	if scope == nil {
		return filter, nil
	}

	station := strings.TrimSpace(scope.GetStationId())
	if station != "" {
		if len(station) > util.StationMaxBytes {
			return filter, paramInvalid("stationId 长度不能超过 %d", util.StationMaxBytes)
		}
		if !validStation(station) {
			return filter, paramInvalid("stationId 仅允许字母、数字与下划线")
		}
		filter.stationID = station
	}

	if len(scope.GetLinkIds()) > maxLinkIDs {
		return filter, paramRange("linkIds 最多 %d 个", maxLinkIDs)
	}
	seenLinkIDs := make(map[string]struct{}, len(scope.GetLinkIds()))
	for _, linkID := range scope.GetLinkIds() {
		linkID = strings.TrimSpace(linkID)
		if linkID == "" {
			continue
		}
		if !util.ValidLinkID(linkID) {
			return filter, paramInvalid("linkIds 包含非法 linkId")
		}
		if _, ok := seenLinkIDs[linkID]; ok {
			continue
		}
		seenLinkIDs[linkID] = struct{}{}
		filter.linkIDs = append(filter.linkIDs, linkID)
	}

	if len(scope.GetPointIds()) > maxPointIDs {
		return filter, paramRange("pointIds 最多 %d 个", maxPointIDs)
	}
	seenPointIDs := make(map[string]struct{}, len(scope.GetPointIds()))
	for _, pointID := range scope.GetPointIds() {
		pointID = strings.TrimSpace(pointID)
		if !util.ValidPointID(pointID) {
			return filter, paramInvalid("pointIds 包含非法 pointId")
		}
		// 重复 pointId 在 group_by=POINT 补零时会生成重复时间轴，这里统一去重。
		if _, ok := seenPointIDs[pointID]; ok {
			continue
		}
		seenPointIDs[pointID] = struct{}{}
		filter.pointIDs = append(filter.pointIDs, pointID)
	}

	if len(scope.GetDeviceIds()) > maxDeviceIDs {
		return filter, paramRange("deviceIds 最多 %d 个", maxDeviceIDs)
	}
	seenDeviceIDs := make(map[string]struct{}, len(scope.GetDeviceIds()))
	for _, deviceID := range scope.GetDeviceIds() {
		deviceID = strings.TrimSpace(deviceID)
		if deviceID == "" {
			continue
		}
		if len(deviceID) > util.DeviceIDMaxBytes {
			return filter, paramInvalid("deviceIds 单项长度不能超过 %d", util.DeviceIDMaxBytes)
		}
		if _, ok := seenDeviceIDs[deviceID]; ok {
			continue
		}
		seenDeviceIDs[deviceID] = struct{}{}
		filter.deviceIDs = append(filter.deviceIDs, deviceID)
	}

	if len(scope.GetBusinessTypes()) > maxBusinessTypes {
		return filter, paramRange("businessTypes 最多 %d 个", maxBusinessTypes)
	}
	seenBusinessTypes := make(map[string]struct{}, len(scope.GetBusinessTypes()))
	for _, businessType := range scope.GetBusinessTypes() {
		businessType = strings.TrimSpace(businessType)
		if businessType == "" {
			continue
		}
		if len(businessType) > util.BusinessTypeMaxBytes {
			return filter, paramInvalid("businessTypes 单项长度不能超过 %d", util.BusinessTypeMaxBytes)
		}
		if _, ok := seenBusinessTypes[businessType]; ok {
			continue
		}
		seenBusinessTypes[businessType] = struct{}{}
		filter.businessTypes = append(filter.businessTypes, businessType)
	}

	return filter, nil
}

// rejectPointIDs 拒绝聚合级接口携带 point_ids。
// 聚合接口在 Go 侧按分组汇总，允许点位子集会破坏「分组维度由 scope 决定」的语义；
// 点位粒度统计应使用对应的点位级接口。
func rejectPointIDs(filter scopeFilter, pointLevelAPI string) error {
	if len(filter.pointIDs) > 0 {
		return paramInvalid("该接口不支持 scope.point_ids，点位粒度统计请使用 %s", pointLevelAPI)
	}
	return nil
}

// parsePointType 解析点位类型，数据类查询一次只允许一种业务模型。
// 是否漏传由调用方用请求字段的显式 presence（proto3 optional）判断，这里只校验取值。
func parsePointType(pointType iecscope.PointType) (pointTypeInfo, error) {
	info, ok := pointTypeInfoByType[pointType]
	if !ok || info.valueColumn == "" {
		return pointTypeInfo{}, paramInvalid("pointType 不合法")
	}
	return info, nil
}

// typesFromList 校验点位类型列表，空列表表示全部类型。
func typesFromList(list []iecscope.PointType) ([]pointTypeInfo, error) {
	if len(list) == 0 {
		return pointTypeInfos, nil
	}
	types := make([]pointTypeInfo, 0, len(list))
	seen := make(map[iecscope.PointType]struct{}, len(list))
	for _, pointType := range list {
		if _, ok := seen[pointType]; ok {
			continue
		}
		info, ok := pointTypeInfoByType[pointType]
		if !ok || info.valueColumn == "" {
			return nil, paramInvalid("pointTypes 包含不支持的类型")
		}
		seen[pointType] = struct{}{}
		types = append(types, info)
	}
	return types, nil
}

// apply 把过滤条件追加到 goqu 数据集。
func (f scopeFilter) apply(ds *goqu.SelectDataset) *goqu.SelectDataset {
	if f.stationID != "" {
		ds = ds.Where(goqu.C("tag_station").Eq(f.stationID))
	}
	if len(f.linkIDs) > 0 {
		ds = ds.Where(goqu.C("tag_link_id").In(f.linkIDs))
	}
	if len(f.pointIDs) > 0 {
		ds = ds.Where(goqu.C("tag_point_id").In(f.pointIDs))
	}
	if len(f.deviceIDs) > 0 {
		ds = ds.Where(goqu.C("tag_device_id").In(f.deviceIDs))
	}
	if len(f.businessTypes) > 0 {
		ds = ds.Where(goqu.C("tag_business_type").In(f.businessTypes))
	}
	return ds
}

// applyTimeRange 把时间范围追加到 goqu 数据集，零值表示不限。
func applyTimeRange(ds *goqu.SelectDataset, start, end time.Time) *goqu.SelectDataset {
	if !start.IsZero() {
		ds = ds.Where(goqu.C("ts").Gte(formatMicroTime(start)))
	}
	if !end.IsZero() {
		ds = ds.Where(goqu.C("ts").Lte(formatMicroTime(end)))
	}
	return ds
}

// dateTimePattern 请求时间必须严格为 yyyy-MM-dd HH:mm:ss。
var dateTimePattern = regexp.MustCompile(`^\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2}$`)

// parseTimeParam 解析请求时间参数，空字符串表示零值。
func parseTimeParam(name, value string) (time.Time, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return time.Time{}, nil
	}
	if !dateTimePattern.MatchString(value) {
		return time.Time{}, paramInvalid("%s 格式应为 yyyy-MM-dd HH:mm:ss", name)
	}
	parsed, err := carbonx.ParseDateTime(value)
	if err != nil {
		return time.Time{}, paramInvalid("%s 格式应为 yyyy-MM-dd HH:mm:ss", name)
	}
	return parsed, nil
}

// parseDurationParam 解析请求时长参数，空字符串使用默认值。
func parseDurationParam(name, value string, defaultValue time.Duration) (time.Duration, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return defaultValue, nil
	}
	parsed, err := time.ParseDuration(value)
	if err != nil || parsed <= 0 {
		return 0, paramInvalid("%s 必须是大于 0 的时长，例如 5m、1h、24h", name)
	}
	return parsed, nil
}

// normalizePageSize 归一化分页大小。
func normalizePageSize(size int64, defaultValue, maxValue int) (int, error) {
	if size < 0 {
		return 0, paramRange("pageSize 不能为负数")
	}
	if size == 0 {
		return defaultValue, nil
	}
	if size > int64(maxValue) {
		return 0, paramRange("pageSize 最大为 %d", maxValue)
	}
	return int(size), nil
}

// normalizePage 归一化页码和页大小，返回 (pageNum, pageSize, error)。
func normalizePage(page, size int64, defaultSize, maxSize int) (int64, int64, error) {
	if page <= 0 {
		page = 1
	}
	if size < 0 {
		return 0, 0, paramRange("pageSize 不能为负数")
	}
	if size == 0 {
		size = int64(defaultSize)
	}
	if size > int64(maxSize) {
		return 0, 0, paramRange("pageSize 最大为 %d", maxSize)
	}
	return page, size, nil
}

// formatMicroTime 以微秒精度格式化时间字面量，零值返回空串。
// 输出为业务时区（carbonx 默认 Asia/Shanghai）墙钟文本，不带时区偏移；
// 与 TDengine 连接 DSN 的 timezone=Asia%2FShanghai 会话时区对齐。
// 入参必须是业务时区时间（carbonx 产出或驱动返回值），否则字面量会整体平移。
func formatMicroTime(value time.Time) string {
	return carbonx.FormatDateTimeMicroOrEmpty(value)
}

// formatSecondTime 以秒精度格式化时间，零值返回空串。
func formatSecondTime(value time.Time) string {
	return carbonx.FormatDateTimeOrEmpty(value)
}

// encodeToken 把内部游标编码为不透明 pageToken。
func encodeToken(value string) string {
	return dbx.EncodeCursor(value)
}

// decodeToken 解析 pageToken，空 token 返回空串。
func decodeToken(token string) (string, error) {
	raw, err := dbx.DecodeCursor(token)
	if err != nil {
		return "", errx.NewErrorByPbCode(extproto.Code__1_00_PAGINATION_INVALID, "pageToken 不合法")
	}
	return raw, nil
}

// decodeOffset 解析偏移量 pageToken，空 token 返回 0。
// 编解码走 dbx 整数游标通用件，解析错误统一映射为 PAGINATION_INVALID。
// 超过 int32 的偏移量在 32 位平台上会截断成非法值，这里统一按非法游标拒绝。
func decodeOffset(token string) (int, error) {
	raw, err := dbx.DecodeIntCursor(token)
	if err != nil {
		return 0, errx.NewErrorByPbCode(extproto.Code__1_00_PAGINATION_INVALID, "pageToken 不合法")
	}
	if raw > math.MaxInt32 {
		return 0, errx.NewErrorByPbCode(extproto.Code__1_00_PAGINATION_INVALID, "pageToken 不合法")
	}
	return int(raw), nil
}

// encodeTimeToken 把 Unix 微秒时间编码为 pageToken。
func encodeTimeToken(micro int64) string {
	return dbx.EncodePrefixedCursor("t:", strconv.FormatInt(micro, 10))
}

// decodeTimeToken 解析时间游标 pageToken。
func decodeTimeToken(token string) (int64, error) {
	raw, err := dbx.DecodePrefixedCursor(token, "t:")
	if err != nil {
		return 0, errx.NewErrorByPbCode(extproto.Code__1_00_PAGINATION_INVALID, "pageToken 不合法")
	}
	if raw == "" {
		return 0, nil
	}
	micro, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || micro <= 0 {
		return 0, errx.NewErrorByPbCode(extproto.Code__1_00_PAGINATION_INVALID, "pageToken 不合法")
	}
	return micro, nil
}

// recordCursor 原始记录 keyset 游标。
//
// 多点位查询时同一采集周期的多条记录 ts 完全相同，单靠时间无法唯一定位，
// 因此用 (ts, point_id) 复合键；比较方向与 ORDER BY 保持一致：
//   - 正序：ts ASC, tag_point_id ASC → ts > 游标 或 (ts = 游标 且 pid > 游标)
//   - 倒序：ts DESC, tag_point_id DESC → ts < 游标 或 (ts = 游标 且 pid < 游标)
type recordCursor struct {
	// Ts 上一页最后一条记录的时间，Unix 微秒。
	Ts int64 `json:"ts"`
	// PointID 上一页最后一条记录的点位 ID。
	PointID string `json:"pid"`
}

// encodeRecordCursor 编码原始记录游标。
func encodeRecordCursor(ts int64, pointID string) (string, error) {
	raw, err := json.Marshal(recordCursor{Ts: ts, PointID: pointID})
	if err != nil {
		return "", fmt.Errorf("encode record cursor: %w", err)
	}
	return dbx.EncodePrefixedCursor("rc:", string(raw)), nil
}

// decodeRecordCursor 解析原始记录游标，缺失或残缺一律按非法游标处理。
func decodeRecordCursor(token string) (recordCursor, error) {
	if token == "" {
		return recordCursor{}, nil
	}
	raw, err := dbx.DecodePrefixedCursor(token, "rc:")
	if err != nil {
		return recordCursor{}, errx.NewErrorByPbCode(extproto.Code__1_00_PAGINATION_INVALID, "pageToken 不合法")
	}
	var cursor recordCursor
	if err := json.Unmarshal([]byte(raw), &cursor); err != nil {
		return recordCursor{}, errx.NewErrorByPbCode(extproto.Code__1_00_PAGINATION_INVALID, "pageToken 不合法")
	}
	if cursor.Ts <= 0 || !util.ValidPointID(cursor.PointID) {
		return recordCursor{}, errx.NewErrorByPbCode(extproto.Code__1_00_PAGINATION_INVALID, "pageToken 不合法")
	}
	return cursor, nil
}

// pointStatsCursor 点位统计 keyset 游标。
//
// 游标是 (排序键, point_id) 的复合键，不是单一 data_count / last_ts：
//   - data_count、last_ts 都可能大量重复（同一窗口内可能有数千个点位
//     data_count 相同），单字段不具备唯一性；
//   - point_id 在结果集中唯一（GROUP BY TBNAME，一个点位一行），
//     与排序键组成严格有序且唯一的元组，保证翻页不重复、不遗漏。
//
// 因此四种排序分别使用：
//   - point_id ASC        → 游标 = point_id
//   - data_count DESC     → 游标 = (data_count, point_id)
//   - last_ts ASC         → 游标 = (last_ts, point_id)
//   - last_ts DESC        → 游标 = (last_ts, point_id)
type pointStatsCursor struct {
	Order     iecscope.PointStatsOrder `json:"order"`
	DataCount int64                    `json:"dc,omitempty"`
	LastTs    int64                    `json:"lt,omitempty"` // Unix 微秒
	PointID   string                   `json:"pid"`
}

// encodePointStatsCursor 编码点位统计游标。
func encodePointStatsCursor(cursor pointStatsCursor) (string, error) {
	jsonBytes, err := json.Marshal(cursor)
	if err != nil {
		return "", fmt.Errorf("encode cursor: %w", err)
	}
	return dbx.EncodePrefixedCursor("ps:", string(jsonBytes)), nil
}

// decodePointStatsCursor 解码点位统计游标。
func decodePointStatsCursor(token string) (pointStatsCursor, error) {
	if token == "" {
		return pointStatsCursor{}, nil
	}
	raw, err := dbx.DecodePrefixedCursor(token, "ps:")
	if err != nil {
		return pointStatsCursor{}, errx.NewErrorByPbCode(extproto.Code__1_00_PAGINATION_INVALID, "pageToken 不合法")
	}
	var cursor pointStatsCursor
	if err := json.Unmarshal([]byte(raw), &cursor); err != nil {
		return pointStatsCursor{}, errx.NewErrorByPbCode(extproto.Code__1_00_PAGINATION_INVALID, "pageToken 不合法")
	}
	// 非空游标必须携带 point_id：它是复合游标的唯一兜底键。
	if cursor.PointID == "" {
		return pointStatsCursor{}, errx.NewErrorByPbCode(extproto.Code__1_00_PAGINATION_INVALID, "pageToken 不合法")
	}
	// 校验 point_id 必须合法
	if !util.ValidPointID(cursor.PointID) {
		return pointStatsCursor{}, errx.NewErrorByPbCode(extproto.Code__1_00_PAGINATION_INVALID, "pageToken 不合法")
	}
	// 校验游标字段与排序方式匹配，避免构造出的残缺游标导致重复/漏页。
	switch cursor.Order {
	case iecscope.PointStatsOrder_POINT_STATS_ORDER_UNSPECIFIED:
		// 默认排序只依赖 point_id。
	case iecscope.PointStatsOrder_POINT_STATS_ORDER_DATA_COUNT_DESC:
		if cursor.DataCount <= 0 {
			return pointStatsCursor{}, errx.NewErrorByPbCode(extproto.Code__1_00_PAGINATION_INVALID, "pageToken 不合法")
		}
	case iecscope.PointStatsOrder_POINT_STATS_ORDER_LAST_TS_ASC,
		iecscope.PointStatsOrder_POINT_STATS_ORDER_LAST_TS_DESC:
		if cursor.LastTs <= 0 {
			return pointStatsCursor{}, errx.NewErrorByPbCode(extproto.Code__1_00_PAGINATION_INVALID, "pageToken 不合法")
		}
	default:
		return pointStatsCursor{}, errx.NewErrorByPbCode(extproto.Code__1_00_PAGINATION_INVALID, "pageToken 不合法")
	}
	return cursor, nil
}

// buildPointStatsKeysetWhere 构建基于 tag 列的 keyset WHERE 条件（仅用于默认 point_id 排序）。
func buildPointStatsKeysetWhere(cursor pointStatsCursor) goqu.Expression {
	if cursor.PointID == "" {
		return nil // 首页，无游标
	}
	// 默认按 point_id 升序：WHERE tag_point_id > cursor
	return goqu.C("tag_point_id").Gt(cursor.PointID)
}

// buildPointStatsKeysetHaving 构建基于聚合列的 keyset HAVING 条件（用于非默认排序）。
//
// 游标是 (排序键, point_id) 的复合键：data_count、last_ts 都可能并列，
// 单字段不唯一，必须用 point_id 兜底，构成严格有序且唯一的分页键。
// 由于 data_count 和 last_ts 是 SELECT 别名，TDengine 的 HAVING 不支持引用
// SELECT 别名（会报 Invalid column name），必须直接写聚合表达式 COUNT(*) / LAST(ts)。
// tag_point_id 虽然是 tag 列，但在 GROUP BY 后每个分组唯一，可以在 HAVING 中引用。
func buildPointStatsKeysetHaving(cursor pointStatsCursor, order iecscope.PointStatsOrder) goqu.Expression {
	if cursor.PointID == "" {
		return nil // 首页，无游标
	}

	switch order {
	case iecscope.PointStatsOrder_POINT_STATS_ORDER_DATA_COUNT_DESC:
		// 按数据量降序：HAVING (COUNT(*) < cursor) OR (COUNT(*) = cursor AND tag_point_id > cursor)
		return goqu.Or(
			goqu.L("COUNT(*) < ?", cursor.DataCount),
			goqu.And(
				goqu.L("COUNT(*) = ?", cursor.DataCount),
				goqu.C("tag_point_id").Gt(cursor.PointID),
			),
		)
	case iecscope.PointStatsOrder_POINT_STATS_ORDER_LAST_TS_ASC:
		// 按最后时间升序：HAVING (LAST(ts) > cursor) OR (LAST(ts) = cursor AND tag_point_id > cursor)
		lastTs := formatMicroTime(time.UnixMicro(cursor.LastTs))
		return goqu.Or(
			goqu.L("LAST(ts) > ?", lastTs),
			goqu.And(
				goqu.L("LAST(ts) = ?", lastTs),
				goqu.C("tag_point_id").Gt(cursor.PointID),
			),
		)
	case iecscope.PointStatsOrder_POINT_STATS_ORDER_LAST_TS_DESC:
		// 按最后时间降序：HAVING (LAST(ts) < cursor) OR (LAST(ts) = cursor AND tag_point_id > cursor)
		lastTs := formatMicroTime(time.UnixMicro(cursor.LastTs))
		return goqu.Or(
			goqu.L("LAST(ts) < ?", lastTs),
			goqu.And(
				goqu.L("LAST(ts) = ?", lastTs),
				goqu.C("tag_point_id").Gt(cursor.PointID),
			),
		)
	default:
		return nil
	}
}

// aggFuncSQL 把契约聚合枚举映射为 SQL 聚合函数。
func aggFuncSQL(fn iecscope.AggregateFunc) (string, error) {
	switch fn {
	case iecscope.AggregateFunc_AGG_FUNC_UNSPECIFIED, iecscope.AggregateFunc_AGG_FUNC_AVG:
		return "AVG", nil
	case iecscope.AggregateFunc_AGG_FUNC_MAX:
		return "MAX", nil
	case iecscope.AggregateFunc_AGG_FUNC_MIN:
		return "MIN", nil
	case iecscope.AggregateFunc_AGG_FUNC_FIRST:
		return "FIRST", nil
	case iecscope.AggregateFunc_AGG_FUNC_LAST:
		return "LAST", nil
	case iecscope.AggregateFunc_AGG_FUNC_SUM:
		return "SUM", nil
	case iecscope.AggregateFunc_AGG_FUNC_COUNT:
		return "COUNT", nil
	default:
		return "", paramInvalid("downsample.func 不合法")
	}
}

// energyIntervalClause 生成能效窗口子句。
// 24h 使用 Asia/Shanghai 本地零点对齐子句；其他粒度使用标准微秒 INTERVAL。
func energyIntervalClause(interval time.Duration) string {
	if interval == 24*time.Hour {
		return tsdbx.DayIntervalClause()
	}
	return tsdbx.IntervalClause(interval)
}

// partitionClause 生成 TDengine 数据切分子句 + 窗口子句。
//
// TDengine 3.x 的窗口子句（INTERVAL）不允许与 GROUP BY 一起使用（报
// "GROUP BY and WINDOW-clause can't be used together"），分组窗口聚合必须用
// PARTITION BY tag；partitionCols 为空时只返回窗口子句（整表汇总）。
// partitionCols 均为内部常量标签列名，不拼接用户输入。
func partitionClause(partitionCols []string, windowClause string) string {
	if len(partitionCols) == 0 {
		return windowClause
	}
	return "PARTITION BY " + strings.Join(partitionCols, ", ") + " " + windowClause
}

// countIntervalClause 生成计数统计各粒度的窗口子句。
// 小时为固定窗口；天/月/年为自然时间单位窗口，按连接时区（Asia/Shanghai）
// 对齐本地自然边界，无需手工 offset 或外层二次归并。
func countIntervalClause(granularity iecscope.TimeGranularity) string {
	switch granularity {
	case iecscope.TimeGranularity_TIME_GRANULARITY_HOUR:
		return "INTERVAL(1h)"
	case iecscope.TimeGranularity_TIME_GRANULARITY_DAY:
		return tsdbx.DayIntervalClause()
	case iecscope.TimeGranularity_TIME_GRANULARITY_MONTH:
		return "INTERVAL(1n)"
	case iecscope.TimeGranularity_TIME_GRANULARITY_YEAR:
		return "INTERVAL(1y)"
	default:
		return ""
	}
}

// parseEnergyGroup 归一化统计分组维度，未指定按 NONE 处理。
func parseEnergyGroup(group iecscope.EnergyGroup) (iecscope.EnergyGroup, error) {
	switch group {
	case iecscope.EnergyGroup_ENERGY_GROUP_UNSPECIFIED, iecscope.EnergyGroup_ENERGY_GROUP_NONE:
		return iecscope.EnergyGroup_ENERGY_GROUP_NONE, nil
	case iecscope.EnergyGroup_ENERGY_GROUP_STATION,
		iecscope.EnergyGroup_ENERGY_GROUP_LINK,
		iecscope.EnergyGroup_ENERGY_GROUP_POINT,
		iecscope.EnergyGroup_ENERGY_GROUP_DEVICE:
		return group, nil
	default:
		return 0, paramInvalid("groupBy 不合法")
	}
}

// parsePointStatsOrder 校验点位统计排序方式。
// 非法枚举值必须显式拒绝，不能静默退化为默认排序，否则游标语义会错乱。
func parsePointStatsOrder(order iecscope.PointStatsOrder) (iecscope.PointStatsOrder, error) {
	switch order {
	case iecscope.PointStatsOrder_POINT_STATS_ORDER_UNSPECIFIED,
		iecscope.PointStatsOrder_POINT_STATS_ORDER_DATA_COUNT_DESC,
		iecscope.PointStatsOrder_POINT_STATS_ORDER_LAST_TS_ASC,
		iecscope.PointStatsOrder_POINT_STATS_ORDER_LAST_TS_DESC:
		return order, nil
	default:
		return iecscope.PointStatsOrder_POINT_STATS_ORDER_UNSPECIFIED, paramInvalid("order 不合法")
	}
}

// parseTimeGranularity 归一化计数统计时间粒度，未指定视为非法。
func parseTimeGranularity(granularity iecscope.TimeGranularity) (iecscope.TimeGranularity, error) {
	switch granularity {
	case iecscope.TimeGranularity_TIME_GRANULARITY_HOUR,
		iecscope.TimeGranularity_TIME_GRANULARITY_DAY,
		iecscope.TimeGranularity_TIME_GRANULARITY_MONTH,
		iecscope.TimeGranularity_TIME_GRANULARITY_YEAR:
		return granularity, nil
	default:
		return 0, paramInvalid("granularity 仅支持 HOUR / DAY / MONTH / YEAR")
	}
}

// validateStatsInterval 校验统计粒度范围。
func validateStatsInterval(interval time.Duration) error {
	if interval < time.Minute || interval > 24*time.Hour {
		return paramRange("interval 必须在 1m 到 24h 之间")
	}
	return nil
}

// validateStatsWindows 校验统计窗口数量与 POINT 分组的样本总量上限。
func validateStatsWindows(start, end time.Time, interval time.Duration, group iecscope.EnergyGroup, pointCount int) error {
	windows := countWindows(start, end, interval)
	if windows > maxEnergyWindows {
		return paramRange("统计窗口数不能超过 %d，请缩小时间范围或调大 interval", maxEnergyWindows)
	}
	if group == iecscope.EnergyGroup_ENERGY_GROUP_POINT && windows*pointCount > maxEnergySamples {
		return paramRange("group_by=POINT 时窗口数 × 点位数不能超过 %d，请缩小范围或调大 interval", maxEnergySamples)
	}
	return nil
}

// countWindows 计算时间范围内的窗口数，start/end 必须已解析非零。
// TDengine 窗口按 epoch 网格对齐，start 落在窗口中间时实际窗口数会比整除多 1，
// 这里按保守口径 +1，保证上限校验不会低估实际窗口数。
func countWindows(start, end time.Time, interval time.Duration) int {
	if interval <= 0 {
		return 0
	}
	span := end.Sub(start)
	if span <= 0 {
		return 0
	}
	return int(span/interval) + 1
}

// validateCountWindows 校验计数统计窗口数量与 POINT 分组样本总量上限。
func validateCountWindows(start, end time.Time, granularity iecscope.TimeGranularity, group iecscope.EnergyGroup, pointCount int) error {
	if isCalendarGranularity(granularity) && end.After(start) {
		days := int(end.Sub(start)/(24*time.Hour)) + 1
		if days > maxCountRangeDays {
			return paramRange("月/年粒度查询时间范围不能超过 %d 天，请缩小时间范围", maxCountRangeDays)
		}
	}
	windows := countWindowsForGranularity(start, end, granularity)
	if windows > maxEnergyWindows {
		return paramRange("统计窗口数不能超过 %d，请缩小时间范围或调大粒度", maxEnergyWindows)
	}
	if group == iecscope.EnergyGroup_ENERGY_GROUP_POINT && windows*pointCount > maxEnergySamples {
		return paramRange("group_by=POINT 时窗口数 × 点位数不能超过 %d，请缩小范围或调大粒度", maxEnergySamples)
	}
	return nil
}

// isCalendarGranularity 判断是否为按本地日历切分的计数统计粒度。
func isCalendarGranularity(granularity iecscope.TimeGranularity) bool {
	return granularity == iecscope.TimeGranularity_TIME_GRANULARITY_MONTH ||
		granularity == iecscope.TimeGranularity_TIME_GRANULARITY_YEAR
}

// countWindowsForGranularity 计算时间范围内的实际窗口数。
// 小时/天按时长折算；月/年按 Asia/Shanghai 日历桶数计算。
func countWindowsForGranularity(start, end time.Time, granularity iecscope.TimeGranularity) int {
	if !end.After(start) {
		return 0
	}
	switch granularity {
	case iecscope.TimeGranularity_TIME_GRANULARITY_HOUR:
		return int(end.Sub(start)/time.Hour) + 1
	case iecscope.TimeGranularity_TIME_GRANULARITY_DAY:
		return int(end.Sub(start)/(24*time.Hour)) + 1
	case iecscope.TimeGranularity_TIME_GRANULARITY_MONTH:
		first := countBucketStart(start, granularity)
		last := countBucketStart(end, granularity)
		return (last.Year()-first.Year())*12 + int(last.Month()-first.Month()) + 1
	case iecscope.TimeGranularity_TIME_GRANULARITY_YEAR:
		first := countBucketStart(start, granularity)
		last := countBucketStart(end, granularity)
		return last.Year() - first.Year() + 1
	default:
		return 0
	}
}

// itoa 转换整数为字符串。
func itoa(value int) string {
	return strconv.Itoa(value)
}

// paramInvalid 构造参数非法错误。
func paramInvalid(format string, args ...any) error {
	return errx.NewErrorByPbCode(extproto.Code__1_00_PARAM_INVALID, append([]any{format}, args...)...)
}

// paramMissing 构造参数缺失错误。
func paramMissing(format string, args ...any) error {
	return errx.NewErrorByPbCode(extproto.Code__1_00_PARAM_MISSING, append([]any{format}, args...)...)
}

// paramRange 构造参数越界错误。
func paramRange(format string, args ...any) error {
	return errx.NewErrorByPbCode(extproto.Code__1_00_PARAM_RANGE, append([]any{format}, args...)...)
}

// dbError 包装时序查询错误。
func dbError(err error) error {
	return errx.NewErrorByPbCodeWrap(extproto.Code__1_00_DB, err, "查询时序数据失败")
}

// dbMutationError 包装时序数据删除错误。
func dbMutationError(err error) error {
	return errx.NewErrorByPbCodeWrap(extproto.Code__1_00_DB, err, "删除时序数据失败")
}

// validStation 校验站点标识，与落库规则对齐：非空且不超过 StationMaxBytes。
// 落库侧 resolveStation 不限制字符集，站点可能含连字符、中文等；查询侧若限制
// 字符集，合法落库的站点将无法被过滤。SQL 侧由 goqu 内联转义保证安全。
func validStation(value string) bool {
	return value != "" && len(value) <= util.StationMaxBytes
}

// valueString 读取任意列值并转为字符串，NULL 返回空串。
func valueString(value any) string {
	return convertor.ToString(value)
}

// valueInt64 读取任意列值并转为 int64，NULL 返回 0。
func valueInt64(value any) int64 {
	if v, ok := value.(bool); ok {
		if v {
			return 1
		}
		return 0
	}
	n, _ := convertor.ToInt(value)
	return n
}

// valueFloat 读取任意列值并转为 float64，NULL 返回 0。
func valueFloat(value any) float64 {
	if v, ok := value.(bool); ok {
		if v {
			return 1
		}
		return 0
	}
	n, _ := convertor.ToFloat(value)
	return n
}

// valueBool 读取任意列值并转为 bool，NULL 返回 false。
func valueBool(value any) bool {
	if v, ok := value.(bool); ok {
		return v
	}
	v, _ := convertor.ToBool(convertor.ToString(value))
	return v
}

// valueUint32 读取任意列值并钳制到 uint32 范围。
func valueUint32(value any) uint32 {
	n := valueInt64(value)
	if n <= 0 {
		return 0
	}
	if n > math.MaxUint32 {
		return math.MaxUint32
	}
	return uint32(n)
}

// valueInt32 读取任意列值并钳制到 int32 范围。
func valueInt32(value any) int32 {
	n := valueInt64(value)
	if n > math.MaxInt32 {
		return math.MaxInt32
	}
	if n < math.MinInt32 {
		return math.MinInt32
	}
	return int32(n)
}

// valueTime 读取任意列值并转为时间，NULL 返回零值。
func valueTime(value any) time.Time {
	switch v := value.(type) {
	case time.Time:
		return v
	case string:
		return parseDBTime(v)
	case []byte:
		return parseDBTime(string(v))
	default:
		return time.Time{}
	}
}

// parseDBTime 解析数据库返回的时间文本，统一按业务时区解释。
// ws 驱动对 TIMESTAMP 直接返回 time.Time 不走此函数；字符串路径是防御：
// 驱动升级或经 REST 通道时可能返回 ISO8601 带时区文本，兜底解析失败按零值处理。
func parseDBTime(value string) time.Time {
	value = strings.TrimSpace(value)
	if value == "" {
		return time.Time{}
	}
	if parsed, err := carbonx.ParseDateTime(value); err == nil {
		return parsed
	}
	if parsed, err := time.Parse(time.RFC3339Nano, value); err == nil {
		return parsed
	}
	return time.Time{}
}

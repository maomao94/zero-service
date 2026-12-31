package logic

import (
	"context"
	"fmt"
	"strings"

	"zero-service/app/iecscope/iecscope"
	"zero-service/app/iecscope/internal/svc"
	"zero-service/common/carbonx"
	"zero-service/common/dbx"
	"zero-service/common/iec104/util"
	"zero-service/model"

	"github.com/doug-martin/goqu/v9"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/mr"
)

// QueryRecordsLogic 原始记录查询。
type QueryRecordsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewQueryRecordsLogic 创建原始记录查询。
func NewQueryRecordsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *QueryRecordsLogic {
	return &QueryRecordsLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// QueryRecords 按点位类型查询原始记录。
//
// 类型决定超表与主值列，客户端必须显式指定；point_ids 为空时查询该类型下的
// 全部点位，此时必须带起止时间，避免整表无界扫描。
func (l *QueryRecordsLogic) QueryRecords(in *iecscope.QueryRecordsReq) (*iecscope.QueryRecordsRes, error) {
	info, err := parsePointType(in.GetPointType())
	if err != nil {
		return nil, err
	}
	if info.valueColumn == "" {
		// UNKNOWN 没有主值列，无法定位数据列集合。
		return nil, paramInvalid("pointType 不支持原始记录查询")
	}

	pointIDs, err := normalizeRecordPointIDs(in.GetPointIds())
	if err != nil {
		return nil, err
	}
	cots, err := normalizeRecordCOTs(in.GetCots())
	if err != nil {
		return nil, err
	}
	linkIDs, err := normalizeRecordLinkIDs(in.GetLinkIds())
	if err != nil {
		return nil, err
	}
	businessTypes, err := normalizeRecordBusinessTypes(in.GetBusinessTypes())
	if err != nil {
		return nil, err
	}
	deviceIDs, err := normalizeRecordDeviceIDs(in.GetDeviceIds())
	if err != nil {
		return nil, err
	}
	bindingHashes, err := normalizeRecordBindingHashes(in.GetBindingHashes())
	if err != nil {
		return nil, err
	}
	if len(pointIDs) == 0 &&
		(strings.TrimSpace(in.GetStartTime()) == "" || strings.TrimSpace(in.GetEndTime()) == "") {
		return nil, paramMissing("未指定 pointIds 时必须指定 startTime 和 endTime")
	}

	start, err := parseTimeParam("startTime", in.GetStartTime())
	if err != nil {
		return nil, err
	}
	end, err := parseTimeParam("endTime", in.GetEndTime())
	if err != nil {
		return nil, err
	}
	pageSize, err := normalizePageSize(in.GetPageSize(), defaultRecordsPageSize, maxRecordsPageSize)
	if err != nil {
		return nil, err
	}
	cursor, err := decodeRecordCursor(in.GetPageToken())
	if err != nil {
		return nil, err
	}
	valueFilter, err := buildRecordValueFilter(info, in.GetValueFilter())
	if err != nil {
		return nil, err
	}

	selects := append(pointTags(), pointColumnsForRecords(info)...)
	query := l.svcCtx.DB.From(info.stable).
		Select(selects...).
		Order(goqu.C("ts").Asc(), goqu.C("tag_binding_hash").Asc()).
		Limit(uint(pageSize + 1))
	if in.GetDesc() {
		query = l.svcCtx.DB.From(info.stable).
			Select(selects...).
			Order(goqu.C("ts").Desc(), goqu.C("tag_binding_hash").Desc()).
			Limit(uint(pageSize + 1))
	}
	query = applyTimeRange(query, start, end)
	if stationID := strings.TrimSpace(in.GetStationId()); stationID != "" {
		query = query.Where(goqu.C("tag_station").Eq(stationID))
	}
	if len(linkIDs) > 0 {
		query = query.Where(goqu.C("tag_link_id").In(linkIDs))
	}
	if len(businessTypes) > 0 {
		query = query.Where(goqu.C("tag_business_type").In(businessTypes))
	}
	if len(deviceIDs) > 0 {
		query = query.Where(goqu.C("tag_device_id").In(deviceIDs))
	}
	if len(pointIDs) > 0 {
		query = query.Where(goqu.C("tag_point_id").In(pointIDs))
	}
	if len(bindingHashes) > 0 {
		query = query.Where(goqu.C("tag_binding_hash").In(bindingHashes))
	}
	if len(cots) > 0 {
		query = query.Where(goqu.C("cot").In(cots))
	}
	if valueFilter.eqBool != nil {
		// 布尔条件用 = TRUE/FALSE 字面量：goqu 的 Eq(bool) 会渲染成 IS TRUE/IS FALSE，
		// TDengine 不支持该语法（已实测）；字面量只有两个常量，不涉及外部输入。
		literal := "FALSE"
		if *valueFilter.eqBool {
			literal = "TRUE"
		}
		query = query.Where(goqu.L(fmt.Sprintf("%s = %s", info.valueColumn, literal)))
	}
	if len(valueFilter.eqDoublePoints) > 0 {
		query = query.Where(goqu.C(info.valueColumn).In(valueFilter.eqDoublePoints))
	}
	if valueFilter.rangeCond != nil {
		query = query.Where(valueFilter.rangeCond)
	}
	if cursor.Ts > 0 {
		query = query.Where(recordKeysetWhere(cursor, in.GetDesc()))
	}

	var (
		rows      []pointRecordRow
		scanErr   error
		pointMeta map[string]model.IecDevicePointMapping
	)
	if len(pointIDs) > 0 {
		// 已知点位集合时可与扫描并发回填关系库元数据，减少一次串行往返。
		mr.FinishVoid(
			func() { scanErr = l.svcCtx.DB.ScanStructs(l.ctx, query, &rows) },
			func() { pointMeta = l.loadPointMeta(pointIDs) },
		)
	} else {
		scanErr = l.svcCtx.DB.ScanStructs(l.ctx, query, &rows)
	}
	if scanErr != nil {
		return nil, dbError(scanErr)
	}
	rows, hasMore := dbx.TrimProbeRows(rows, pageSize)
	if len(pointIDs) == 0 {
		// 未指定点位时点位 ID 只有扫描后才知道；Store 内部已去重并跳过空串。
		for _, row := range rows {
			pointIDs = append(pointIDs, row.PointID)
		}
		pointMeta = l.loadPointMeta(pointIDs)
	}

	records := make([]*iecscope.PointRecord, 0, len(rows))
	for _, row := range rows {
		var mapping *model.IecDevicePointMapping
		if meta, ok := pointMeta[row.PointID]; ok {
			mapping = &meta
		}
		records = append(records, toPointRecord(row, info, mapping))
	}
	if len(records) > 0 {
		deviceKeys := make([]model.DeviceKey, 0, len(records))
		for _, record := range records {
			deviceKeys = append(deviceKeys, model.DeviceKey{Station: record.GetStationId(), DeviceId: record.GetDeviceId()})
		}
		devices, deviceErr := l.svcCtx.IecDeviceStore.FindByKeys(l.ctx, deviceKeys)
		if deviceErr != nil {
			// 名称只是展示增强，查询失败不阻断主流程。
			logx.WithContext(l.ctx).Errorf("load device names failed | 查询设备名称失败, error: %v", deviceErr)
		}
		for _, record := range records {
			if mapping, ok := pointMeta[record.GetPointId()]; ok {
				record.PointName = mapping.PointName.String
			}
			key := model.DeviceKey{Station: record.GetStationId(), DeviceId: record.GetDeviceId()}
			if device, ok := devices[key]; ok {
				record.DeviceName = device.DeviceName
			}
		}
	}
	nextPageToken := ""
	if hasMore && len(rows) > 0 {
		last := rows[len(rows)-1]
		nextPageToken, err = encodeRecordCursor(last.Ts.UnixMicro(), last.BindingHash)
		if err != nil {
			return nil, err
		}
	}
	return &iecscope.QueryRecordsRes{
		Records:       records,
		NextPageToken: nextPageToken,
	}, nil
}

// loadPointMeta 按点位 ID 回填名称与 coa/ioa（关系库为准），失败只记日志、不阻断查询。
func (l *QueryRecordsLogic) loadPointMeta(pointIDs []string) map[string]model.IecDevicePointMapping {
	mappings, err := l.svcCtx.DevicePointMappingStore.FindPointMappingsByPointIDs(l.ctx, pointIDs)
	if err != nil {
		logx.WithContext(l.ctx).Errorf("load point meta failed | 查询点位元数据失败, error: %v", err)
		return nil
	}
	return mappings
}

// normalizeRecordPointIDs 校验并去重点位集合。
func normalizeRecordPointIDs(pointIDs []string) ([]string, error) {
	if len(pointIDs) == 0 {
		return nil, nil
	}
	if len(pointIDs) > maxRecordsPointIDs {
		return nil, paramRange("pointIds 最多 %d 个", maxRecordsPointIDs)
	}
	seen := make(map[string]struct{}, len(pointIDs))
	out := make([]string, 0, len(pointIDs))
	for _, pointID := range pointIDs {
		pointID = strings.TrimSpace(pointID)
		if !util.ValidPointID(pointID) {
			return nil, paramInvalid("pointIds 含非法点位 ID: %s", pointID)
		}
		if _, ok := seen[pointID]; ok {
			continue
		}
		seen[pointID] = struct{}{}
		out = append(out, pointID)
	}
	return out, nil
}

// normalizeRecordCOTs 校验并去重传送原因过滤集合。
//
// 只校验协议有效范围（0~47），不校验是否为字典已定义项：过滤条件由前端
// 按字典自行定义，传保留位最多查不到数据，不阻断查询。
func normalizeRecordCOTs(cots []int32) ([]int32, error) {
	if len(cots) == 0 {
		return nil, nil
	}
	if len(cots) > maxRecordCOTValues {
		return nil, paramRange("cots 最多 %d 个", maxRecordCOTValues)
	}
	seen := make(map[int32]struct{}, len(cots))
	out := make([]int32, 0, len(cots))
	for _, cot := range cots {
		if cot < 0 || cot > maxCOTValue {
			return nil, paramRange("cots 取值必须在 0~%d 之间", maxCOTValue)
		}
		if _, ok := seen[cot]; ok {
			continue
		}
		seen[cot] = struct{}{}
		out = append(out, cot)
	}
	return out, nil
}

// normalizeRecordLinkIDs 校验并去重链路过滤集合，校验口径与 Scope 一致。
func normalizeRecordLinkIDs(linkIDs []string) ([]string, error) {
	if len(linkIDs) == 0 {
		return nil, nil
	}
	if len(linkIDs) > maxLinkIDs {
		return nil, paramRange("linkIds 最多 %d 个", maxLinkIDs)
	}
	seen := make(map[string]struct{}, len(linkIDs))
	out := make([]string, 0, len(linkIDs))
	for _, linkID := range linkIDs {
		linkID = strings.TrimSpace(linkID)
		if linkID == "" {
			continue
		}
		if !util.ValidLinkID(linkID) {
			return nil, paramInvalid("linkIds 包含非法 linkId")
		}
		if _, ok := seen[linkID]; ok {
			continue
		}
		seen[linkID] = struct{}{}
		out = append(out, linkID)
	}
	return out, nil
}

// normalizeRecordDeviceIDs 校验并去重设备过滤集合，校验口径与 Scope 一致。
func normalizeRecordDeviceIDs(deviceIDs []string) ([]string, error) {
	if len(deviceIDs) == 0 {
		return nil, nil
	}
	if len(deviceIDs) > maxDeviceIDs {
		return nil, paramRange("deviceIds 最多 %d 个", maxDeviceIDs)
	}
	seen := make(map[string]struct{}, len(deviceIDs))
	out := make([]string, 0, len(deviceIDs))
	for _, deviceID := range deviceIDs {
		deviceID = strings.TrimSpace(deviceID)
		if deviceID == "" {
			continue
		}
		if len(deviceID) > util.DeviceIDMaxBytes {
			return nil, paramInvalid("deviceIds 单项长度不能超过 %d", util.DeviceIDMaxBytes)
		}
		if _, ok := seen[deviceID]; ok {
			continue
		}
		seen[deviceID] = struct{}{}
		out = append(out, deviceID)
	}
	return out, nil
}

// normalizeRecordBusinessTypes 校验并去重业务类型过滤集合，校验口径与 Scope 一致。
func normalizeRecordBusinessTypes(businessTypes []string) ([]string, error) {
	if len(businessTypes) == 0 {
		return nil, nil
	}
	if len(businessTypes) > maxBusinessTypes {
		return nil, paramRange("businessTypes 最多 %d 个", maxBusinessTypes)
	}
	seen := make(map[string]struct{}, len(businessTypes))
	out := make([]string, 0, len(businessTypes))
	for _, businessType := range businessTypes {
		businessType = strings.TrimSpace(businessType)
		if businessType == "" {
			continue
		}
		if len(businessType) > util.BusinessTypeMaxBytes {
			return nil, paramInvalid("businessTypes 单项长度不能超过 %d", util.BusinessTypeMaxBytes)
		}
		if _, ok := seen[businessType]; ok {
			continue
		}
		seen[businessType] = struct{}{}
		out = append(out, businessType)
	}
	return out, nil
}

// normalizeRecordBindingHashes 校验并去重绑定指纹过滤集合。
func normalizeRecordBindingHashes(bindingHashes []string) ([]string, error) {
	if len(bindingHashes) == 0 {
		return nil, nil
	}
	if len(bindingHashes) > maxRecordsBindingHashes {
		return nil, paramRange("bindingHashes 最多 %d 个", maxRecordsBindingHashes)
	}
	seen := make(map[string]struct{}, len(bindingHashes))
	out := make([]string, 0, len(bindingHashes))
	for _, hash := range bindingHashes {
		hash = strings.TrimSpace(hash)
		if hash == "" {
			continue
		}
		if !util.ValidBindingHash(hash) {
			return nil, paramInvalid("bindingHashes 含非法绑定指纹: %s", hash)
		}
		if _, ok := seen[hash]; ok {
			continue
		}
		seen[hash] = struct{}{}
		out = append(out, hash)
	}
	return out, nil
}

// recordKeysetWhere 构造 (ts, binding_hash) 复合键的下一页条件。
//
// 多条记录 ts 可能完全相同，只用 ts 会跳过同时间的其他记录，
// 因此第二排序键必须是绑定指纹，且比较方向与 ORDER BY 一致。
func recordKeysetWhere(cursor recordCursor, desc bool) goqu.Expression {
	// 游标是 Unix 微秒，必须按业务时区格式化：驱动按 DSN 的 timezone 写库，
	// 直接用本地时区格式化会在非上海时区的部署机上整体平移。
	ts := carbonx.FormatUnixMicro(cursor.Ts)
	if desc {
		return goqu.Or(
			goqu.C("ts").Lt(ts),
			goqu.And(goqu.C("ts").Eq(ts), goqu.C("tag_binding_hash").Lt(cursor.BindingHash)),
		)
	}
	return goqu.Or(
		goqu.C("ts").Gt(ts),
		goqu.And(goqu.C("ts").Eq(ts), goqu.C("tag_binding_hash").Gt(cursor.BindingHash)),
	)
}

// recordValueFilter 主值过滤条件；零值表示不过滤。
type recordValueFilter struct {
	// eqBool 布尔主值筛选，仅单点遥信。
	eqBool *bool
	// eqDoublePoints 双点状态多选筛选，仅双点遥信。
	eqDoublePoints []uint32
	// rangeCond 数值区间条件。
	rangeCond goqu.Expression
}

// buildRecordValueFilter 校验并构造主值过滤条件。
//
// 只有数值型点位支持区间：遥信/比特串/保护事件的主值是状态或位串，做大小比较
// 没有业务含义；布尔三态只对单点遥信开放，双点状态枚举只对双点遥信开放。
func buildRecordValueFilter(info pointTypeInfo, filter *iecscope.ValueFilter) (recordValueFilter, error) {
	var out recordValueFilter
	if filter == nil {
		return out, nil
	}
	valueRange := filter.GetRange()
	hasBool := filter.BoolValue != nil
	hasDoublePoints := len(filter.GetDoublePointValues()) > 0
	filterCount := 0
	if valueRange != nil {
		filterCount++
	}
	if hasBool {
		filterCount++
	}
	if hasDoublePoints {
		filterCount++
	}
	if filterCount > 1 {
		return out, paramInvalid("valueFilter 的 range、boolValue 与 doublePointValues 不能同时使用")
	}
	if hasBool {
		if info.pointType != PointType_POINT_TYPE_SINGLE_POINT {
			return out, paramInvalid("boolValue 仅单点遥信支持")
		}
		out.eqBool = filter.BoolValue
		return out, nil
	}
	if hasDoublePoints {
		if info.pointType != PointType_POINT_TYPE_DOUBLE_POINT {
			return out, paramInvalid("doublePointValues 仅双点遥信支持")
		}
		for _, value := range filter.GetDoublePointValues() {
			if value > 3 {
				return out, paramInvalid("doublePointValues 取值范围为 0~3")
			}
		}
		out.eqDoublePoints = filter.GetDoublePointValues()
		return out, nil
	}
	if valueRange == nil {
		return out, nil
	}
	if !supportsValueRange(info.pointType) {
		return out, paramInvalid("点位类型 %s 的主值不支持区间过滤",
			PointType_name[int32(info.pointType)])
	}
	if valueRange.MinValue == nil && valueRange.MaxValue == nil {
		return out, paramInvalid("range 至少需要 minValue 或 maxValue")
	}
	if valueRange.MinValue != nil && valueRange.MaxValue != nil && *valueRange.MinValue > *valueRange.MaxValue {
		return out, paramInvalid("range 的 minValue 不能大于 maxValue")
	}

	// 用 goqu.Op 表达动态比较符，避免手工拼运算符。
	// TDengine 会把整型主值与浮点边界按数值提升比较，无需显式 CAST。
	conds := make([]goqu.Expression, 0, 2)
	if valueRange.MinValue != nil {
		op := "gte"
		if valueRange.GetMinExclusive() {
			op = "gt"
		}
		conds = append(conds, goqu.Ex{info.valueColumn: goqu.Op{op: *valueRange.MinValue}})
	}
	if valueRange.MaxValue != nil {
		op := "lte"
		if valueRange.GetMaxExclusive() {
			op = "lt"
		}
		conds = append(conds, goqu.Ex{info.valueColumn: goqu.Op{op: *valueRange.MaxValue}})
	}
	out.rangeCond = goqu.And(conds...)
	return out, nil
}

// supportsValueRange 判断点位类型的主值能否做数值区间比较。
func supportsValueRange(pointType PointType) bool {
	switch pointType {
	case PointType_POINT_TYPE_MEASURED_SCALED,
		PointType_POINT_TYPE_MEASURED_NORMAL,
		PointType_POINT_TYPE_MEASURED_FLOAT,
		PointType_POINT_TYPE_COUNTER,
		PointType_POINT_TYPE_STEP_POSITION:
		return true
	default:
		return false
	}
}

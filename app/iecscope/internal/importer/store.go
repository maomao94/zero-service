package importer

import (
	"context"
	"fmt"
	"strings"
	"time"

	"zero-service/common/dbx"
	"zero-service/common/gormx"
	"zero-service/common/iec104/util"
	"zero-service/common/importx"
	"zero-service/common/tool"
	"zero-service/model"

	"gorm.io/gorm"
)

const (
	// importQueryChunk 批量预查已有记录时单条 IN 查询的元素上限。
	importQueryChunk = 500
)

// DeviceImportRow 设备表台账解析后的单行数据。
type DeviceImportRow struct {
	RowNumber  int
	RawValues  []string
	Station    string
	DeviceID   string
	DeviceName string
	DeviceType string
	DeptCode   string
}

// PointImportRow 点表台账解析后的单行数据。
type PointImportRow struct {
	// RowNumber 台账文件中的原始行号，用于错误提示与问题明细导出。
	RowNumber int
	// RawValues 按台账模板列顺序整理的原始单元格值，用于问题明细导出。
	RawValues    []string
	Station      string
	LinkKey      string
	LinkID       string
	Coa          int
	Ioa          int
	PointID      string
	DeviceID     string
	PointName    string
	BusinessType string
	PointType    int
	// EnablePush 为 nil 表示台账未填写，新增默认 1、更新保留原值。
	EnablePush  *int
	Description string
	Ext1        string
	Ext2        string
	Ext3        string
	Ext4        string
	Ext5        string
	DeptCode    string
}

type importStore struct {
	db *gormx.DB
}

func newImportStore(db *gormx.DB) *importStore {
	return &importStore{db: db}
}

func uniqueImportValues[T comparable](items []T) []T {
	out := make([]T, 0, len(items))
	seen := make(map[T]struct{}, len(items))
	for _, item := range items {
		if _, ok := seen[item]; ok {
			continue
		}
		seen[item] = struct{}{}
		out = append(out, item)
	}
	return out
}

func assignedImportValue(value string) bool {
	return value != "" && value != util.Unassigned
}

func newImportBaseModel(now time.Time) gormx.LegacyStringBaseModel {
	return gormx.LegacyStringBaseModel{
		LegacyTimeMixin: gormx.LegacyTimeMixin{
			CreateTime: now,
			UpdateTime: now,
		},
	}
}

func nullableImportString(value string) any {
	if value == "" {
		return nil
	}
	return value
}

type batchUpdateColumn[T any] struct {
	name  string
	value func(T) any
}

// batchUpdateByID 按主键批量更新多行，底层根据数据库方言分发到对应的批量更新 SQL 模板。
// model 与 column.name 仅接受代码内常量，不能传入外部输入。
func batchUpdateByID[T any](
	tx *gorm.DB,
	model any,
	updates []T,
	idOf func(T) string,
	columns []batchUpdateColumn[T],
	operator string,
	now time.Time,
) error {
	if len(updates) == 0 {
		return nil
	}
	updateColumns := make([]dbx.BatchUpdateColumn[T], len(columns))
	for i, column := range columns {
		updateColumns[i] = dbx.BatchUpdateColumn[T]{Name: column.name, Value: column.value}
	}
	fixed := make([]dbx.BatchUpdateSet, 0, 4)
	if operator != "" {
		fixed = append(fixed, dbx.BatchUpdateSet{Name: "update_user", Value: operator})
	}
	fixed = append(fixed,
		dbx.BatchUpdateSet{Name: "update_time", Value: now},
		dbx.BatchUpdateSet{Name: "is_deleted", Value: 0},
		dbx.BatchUpdateSet{Name: "delete_time", Value: nil},
	)
	return dbx.BatchUpdateByID(tx, model, updates, idOf, updateColumns, fixed)
}

type importingDeviceKey struct {
	station  string
	deviceID string
}

func deviceImportKey(row DeviceImportRow) importingDeviceKey {
	return importingDeviceKey{station: row.Station, deviceID: row.DeviceID}
}

// importDevices 批量刷新设备表（切片入口）。
func (s *importStore) importDevices(ctx context.Context, rows []DeviceImportRow, operator string, progress func(importx.Progress)) (created, updated int64, err error) {
	stats, err := s.importDevicesStream(ctx, operator, importx.SourceFromSlice(rows), importx.Callbacks{OnProgress: progress})
	return stats.Created, stats.Updated, err
}

// importDevicesStream 流式批量刷新设备表：边解析边按 500 行分批 upsert，内存占用与文件行数无关。
// 单行格式错误由解析层回调跳过；每批独立事务提交，数据库写入失败只回滚当前批并保留已提交批次数与统计。
func (s *importStore) importDevicesStream(ctx context.Context, operator string, source importx.Source[DeviceImportRow], callbacks importx.Callbacks) (importx.Progress, error) {
	operator = strings.TrimSpace(operator)
	return importx.Stream(ctx, s.db, source, importx.Options[DeviceImportRow, importingDeviceKey]{
		KeyOf: deviceImportKey,
		Prepare: func(tx *gorm.DB, rows []DeviceImportRow) (map[importingDeviceKey]struct{}, error) {
			return prepareDeviceImportBatch(tx, rows, operator)
		},
	}, callbacks)
}

func prepareDeviceImportBatch(tx *gorm.DB, rows []DeviceImportRow, operator string) (map[importingDeviceKey]struct{}, error) {
	existing, err := loadExistingDevicesForImport(tx, rows)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	existingKeys := make(map[importingDeviceKey]struct{}, len(rows))
	newDevices := make([]*model.IecDevice, 0, len(rows))
	updates := make([]deviceImportUpdate, 0, len(rows))
	for _, row := range rows {
		key := deviceImportKey(row)
		if existingDevice, exists := existing[key]; exists {
			existingKeys[key] = struct{}{}
			updates = append(updates, deviceImportUpdate{ID: existingDevice.Id, Row: row})
			continue
		}
		newDevices = append(newDevices, &model.IecDevice{
			LegacyStringBaseModel: newImportBaseModel(now),
			CreateUser:            operator,
			UpdateUser:            operator,
			DeviceName:            row.DeviceName,
			DeviceType:            row.DeviceType,
			DeptCode:              row.DeptCode,
			Station:               row.Station,
			DeviceId:              row.DeviceID,
		})
	}
	if len(newDevices) > 0 {
		if err := tx.Create(&newDevices).Error; err != nil {
			return nil, err
		}
	}
	if err := updateExistingDevices(tx, updates, operator, now); err != nil {
		return nil, err
	}
	return existingKeys, nil
}

// loadExistingDevicesForImport 按场站分组后使用 (station, device_id) 索引精确预查已有设备。
// 避免组合 OR 条件导致数据库只按 station 前导列扫描整站数据，使大批量导入退化为 O(N²)。
func loadExistingDevicesForImport(tx *gorm.DB, rows []DeviceImportRow) (map[importingDeviceKey]model.IecDevice, error) {
	grouped := make(map[string][]string, len(rows))
	for _, row := range rows {
		grouped[row.Station] = append(grouped[row.Station], row.DeviceID)
	}
	out := make(map[importingDeviceKey]model.IecDevice, len(rows))
	for station, deviceIDs := range grouped {
		for start := 0; start < len(deviceIDs); start += importQueryChunk {
			end := min(start+importQueryChunk, len(deviceIDs))
			var found []model.IecDevice
			if err := tx.Unscoped().
				Where("station = ? AND device_id IN ?", station, deviceIDs[start:end]).
				Find(&found).Error; err != nil {
				return nil, err
			}
			for _, device := range found {
				out[importingDeviceKey{station: device.Station, deviceID: device.DeviceId}] = device
			}
		}
	}
	return out, nil
}

// loadExistingDeviceKeysForImport 按场站分组预查已存在设备业务键，供点表导入校验设备引用。
func loadExistingDeviceKeysForImport(tx *gorm.DB, keys []importingDeviceKey) (map[importingDeviceKey]struct{}, error) {
	grouped := make(map[string][]string, len(keys))
	for _, key := range keys {
		if key.station == "" || key.deviceID == "" {
			continue
		}
		grouped[key.station] = append(grouped[key.station], key.deviceID)
	}
	found := make(map[importingDeviceKey]struct{}, len(keys))
	for station, deviceIDs := range grouped {
		for start := 0; start < len(deviceIDs); start += importQueryChunk {
			end := min(start+importQueryChunk, len(deviceIDs))
			var devices []model.IecDevice
			if err := tx.Model(&model.IecDevice{}).
				Select("station", "device_id").
				Where("station = ? AND device_id IN ?", station, deviceIDs[start:end]).
				Find(&devices).Error; err != nil {
				return nil, err
			}
			for _, device := range devices {
				found[importingDeviceKey{station: device.Station, deviceID: device.DeviceId}] = struct{}{}
			}
		}
	}
	return found, nil
}

type deviceImportUpdate struct {
	ID  string
	Row DeviceImportRow
}

var deviceImportUpdateColumns = []batchUpdateColumn[deviceImportUpdate]{
	{name: "device_name", value: func(update deviceImportUpdate) any { return update.Row.DeviceName }},
	{name: "device_type", value: func(update deviceImportUpdate) any { return update.Row.DeviceType }},
	{name: "dept_code", value: func(update deviceImportUpdate) any { return update.Row.DeptCode }},
}

func updateExistingDevices(tx *gorm.DB, updates []deviceImportUpdate, operator string, now time.Time) error {
	return batchUpdateByID(tx, &model.IecDevice{}, updates,
		func(update deviceImportUpdate) string { return update.ID },
		deviceImportUpdateColumns, operator, now)
}

type importingPointKey struct {
	linkID string
	coa    int
	ioa    int
}

func pointImportKey(row PointImportRow) importingPointKey {
	return importingPointKey{linkID: row.LinkID, coa: row.Coa, ioa: row.Ioa}
}

// importPointMappings 批量刷新点位映射（切片入口）。
func (s *importStore) importPointMappings(ctx context.Context, rows []PointImportRow, operator string, progress func(importx.Progress)) (created, updated int64, err error) {
	stats, err := s.importPointMappingsStream(ctx, operator, importx.SourceFromSlice(rows), importx.Callbacks{OnProgress: progress})
	return stats.Created, stats.Updated, err
}

// importPointMappingsStream 流式批量刷新点位映射：边解析边按 500 行分批校验设备并 upsert。
// 单行格式错误或跨行校验失败的行会被跳过并计入 Ignored；每批独立事务提交，
// 数据库写入失败只回滚当前批并保留已提交批次数与统计。
func (s *importStore) importPointMappingsStream(ctx context.Context, operator string, source importx.Source[PointImportRow], callbacks importx.Callbacks) (importx.Progress, error) {
	operator = strings.TrimSpace(operator)
	return importx.Stream(ctx, s.db, source, importx.Options[PointImportRow, importingPointKey]{
		KeyOf:  pointImportKey,
		Filter: filterValidPointRows,
		Prepare: func(tx *gorm.DB, rows []PointImportRow) (map[importingPointKey]struct{}, error) {
			return preparePointImportBatch(tx, rows, operator)
		},
	}, callbacks)
}

func preparePointImportBatch(tx *gorm.DB, rows []PointImportRow, operator string) (map[importingPointKey]struct{}, error) {
	existing, err := loadExistingPointMappingsForImport(tx, rows)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	existingKeys := make(map[importingPointKey]struct{}, len(rows))
	newMappings := make([]map[string]any, 0, len(rows))
	updates := make([]pointImportUpdate, 0, len(rows))
	for _, row := range rows {
		key := pointImportKey(row)
		current, exists := existing[key]
		if exists {
			existingKeys[key] = struct{}{}
		}
		pointType, enablePush := effectivePointAssignment(row, current, exists)
		pointID := row.PointID
		if pointID == "" {
			pointID = util.PointID(row.LinkID, uint32(row.Coa), int64(row.Ioa))
		}
		if exists {
			updates = append(updates, pointImportUpdate{
				ID:         current.Id,
				Row:        row,
				PointID:    pointID,
				PointType:  pointType,
				EnablePush: enablePush,
			})
			continue
		}
		id, idErr := tool.SimpleUUID()
		if idErr != nil {
			return nil, idErr
		}
		newMappings = append(newMappings, newPointMappingRecord(id, now, operator, row, pointID, pointType, enablePush))
	}
	if len(newMappings) > 0 {
		if err := tx.Model(&model.IecDevicePointMapping{}).Create(&newMappings).Error; err != nil {
			return nil, err
		}
	}
	if err := updateExistingPointMappings(tx, updates, operator, now); err != nil {
		return nil, err
	}
	return existingKeys, nil
}

func effectivePointAssignment(row PointImportRow, current model.IecDevicePointMapping, exists bool) (pointType, enablePush int) {
	pointType = row.PointType
	enablePush = 1
	if exists {
		if pointType == 0 {
			pointType = current.PointType
		}
		if row.EnablePush == nil {
			enablePush = current.EnablePush
		}
	}
	if row.EnablePush != nil {
		enablePush = *row.EnablePush
	}
	return pointType, enablePush
}

// newPointMappingRecord 使用 map 批量写入，确保 enable_push 显式写入调用方给定值（含 0）。
func newPointMappingRecord(id string, now time.Time, operator string, row PointImportRow, pointID string, pointType, enablePush int) map[string]any {
	return map[string]any{
		"id":            id,
		"create_time":   now,
		"update_time":   now,
		"delete_time":   nil,
		"is_deleted":    0,
		"create_user":   operator,
		"update_user":   operator,
		"dept_code":     row.DeptCode,
		"station":       row.Station,
		"link_key":      row.LinkKey,
		"link_id":       row.LinkID,
		"point_id":      pointID,
		"binding_hash":  util.BindingHash(pointID, row.DeviceID, row.BusinessType),
		"coa":           row.Coa,
		"ioa":           row.Ioa,
		"device_id":     row.DeviceID,
		"business_type": row.BusinessType,
		"point_type":    pointType,
		"point_name":    nullableImportString(row.PointName),
		"enable_push":   enablePush,
		"description":   nullableImportString(row.Description),
		"ext_1":         nullableImportString(row.Ext1),
		"ext_2":         nullableImportString(row.Ext2),
		"ext_3":         nullableImportString(row.Ext3),
		"ext_4":         nullableImportString(row.Ext4),
		"ext_5":         nullableImportString(row.Ext5),
	}
}

// filterValidPointRows 在每批写入前校验设备与业务类型引用，返回可写入行与非法行问题列表。
func filterValidPointRows(tx *gorm.DB, rows []PointImportRow) ([]PointImportRow, []importx.Issue, error) {
	deviceKeys := make([]importingDeviceKey, 0, len(rows))
	seenDevices := make(map[importingDeviceKey]struct{}, len(rows))
	codes := make([]string, 0, len(rows))
	for _, row := range rows {
		if assignedImportValue(row.DeviceID) {
			key := importingDeviceKey{station: row.Station, deviceID: row.DeviceID}
			if _, exists := seenDevices[key]; !exists {
				seenDevices[key] = struct{}{}
				deviceKeys = append(deviceKeys, key)
			}
		}
		if assignedImportValue(row.BusinessType) {
			codes = append(codes, row.BusinessType)
		}
	}
	foundDevices, err := loadExistingDeviceKeysForImport(tx, deviceKeys)
	if err != nil {
		return nil, nil, err
	}

	codes = uniqueImportValues(codes)
	enabled := make(map[string]struct{}, len(codes))
	for start := 0; start < len(codes); start += importQueryChunk {
		end := min(start+importQueryChunk, len(codes))
		var existingCodes []string
		if err := tx.Model(&model.IecBusinessType{}).
			Where("code IN ? AND enabled = ?", codes[start:end], 1).
			Pluck("code", &existingCodes).Error; err != nil {
			return nil, nil, err
		}
		for _, code := range existingCodes {
			enabled[code] = struct{}{}
		}
	}

	existingLinks, err := loadIecLinksForImport(tx, rows)
	if err != nil {
		return nil, nil, err
	}

	validRows := make([]PointImportRow, 0, len(rows))
	issues := make([]importx.Issue, 0)
	for _, row := range rows {
		if existing, ok := existingLinks[row.LinkID]; ok {
			if existing.Station != strings.TrimSpace(row.Station) || existing.LinkKey != strings.TrimSpace(row.LinkKey) {
				issues = append(issues, importx.Issue{
					RowNumber: row.RowNumber,
					Values:    row.RawValues,
					Reason: fmt.Sprintf(
						"链路 %s 当前归属场站/业务键为 %s/%s，与导入行 %s/%s 不一致",
						row.LinkKey, existing.Station, existing.LinkKey, row.Station, row.LinkKey),
				})
				continue
			}
		} else {
			issues = append(issues, importx.Issue{
				RowNumber: row.RowNumber,
				Values:    row.RawValues,
				Reason: fmt.Sprintf(
					"链路 %s 不存在，请先配置链路（场站 %s）后再导入点位台账",
					row.LinkKey, row.Station),
			})
			continue
		}
		if assignedImportValue(row.DeviceID) {
			if _, ok := foundDevices[importingDeviceKey{station: row.Station, deviceID: row.DeviceID}]; !ok {
				issues = append(issues, importx.Issue{
					RowNumber: row.RowNumber,
					Values:    row.RawValues,
					Reason: fmt.Sprintf("设备 %s 在场站 %s 中不存在，请先导入设备台账或检查设备ID",
						row.DeviceID, row.Station),
				})
				continue
			}
		}
		if assignedImportValue(row.BusinessType) {
			if _, ok := enabled[row.BusinessType]; !ok {
				issues = append(issues, importx.Issue{
					RowNumber: row.RowNumber,
					Values:    row.RawValues,
					Reason:    fmt.Sprintf("业务类型编码 %s 未配置或已停用，请先在业务类型中配置", row.BusinessType),
				})
				continue
			}
		}
		validRows = append(validRows, row)
	}
	return validRows, issues, nil
}

// loadIecLinksForImport 批量预查已存在的链路表记录，用于导入前链路存在性与归属校验。
func loadIecLinksForImport(tx *gorm.DB, rows []PointImportRow) (map[string]model.IecLink, error) {
	ids := make([]string, 0, len(rows))
	seen := make(map[string]struct{}, len(rows))
	for _, row := range rows {
		linkID := strings.TrimSpace(row.LinkID)
		if linkID == "" {
			continue
		}
		if _, ok := seen[linkID]; ok {
			continue
		}
		seen[linkID] = struct{}{}
		ids = append(ids, linkID)
	}
	out := make(map[string]model.IecLink, len(ids))
	for start := 0; start < len(ids); start += importQueryChunk {
		end := min(start+importQueryChunk, len(ids))
		var links []model.IecLink
		if err := tx.Where("link_id IN ?", ids[start:end]).Find(&links).Error; err != nil {
			return nil, err
		}
		for i := range links {
			out[links[i].LinkId] = links[i]
		}
	}
	return out, nil
}

// loadExistingPointMappingsForImport 按 (link_id, coa) 分组后使用唯一索引精确预查已有映射。
func loadExistingPointMappingsForImport(tx *gorm.DB, rows []PointImportRow) (map[importingPointKey]model.IecDevicePointMapping, error) {
	type queryGroupKey struct {
		linkID string
		coa    int
	}
	grouped := make(map[queryGroupKey][]int, len(rows))
	for _, row := range rows {
		key := queryGroupKey{linkID: row.LinkID, coa: row.Coa}
		grouped[key] = append(grouped[key], row.Ioa)
	}
	out := make(map[importingPointKey]model.IecDevicePointMapping, len(rows))
	for group, ioas := range grouped {
		for start := 0; start < len(ioas); start += importQueryChunk {
			end := min(start+importQueryChunk, len(ioas))
			var found []model.IecDevicePointMapping
			if err := tx.Unscoped().
				Where("link_id = ? AND coa = ? AND ioa IN ?", group.linkID, group.coa, ioas[start:end]).
				Find(&found).Error; err != nil {
				return nil, err
			}
			for _, mapping := range found {
				out[importingPointKey{linkID: mapping.LinkId, coa: mapping.Coa, ioa: mapping.Ioa}] = mapping
			}
		}
	}
	return out, nil
}

type pointImportUpdate struct {
	ID         string
	Row        PointImportRow
	PointID    string
	PointType  int
	EnablePush int
}

var pointImportUpdateColumns = []batchUpdateColumn[pointImportUpdate]{
	{name: "station", value: func(update pointImportUpdate) any { return update.Row.Station }},
	{name: "link_key", value: func(update pointImportUpdate) any { return update.Row.LinkKey }},
	{name: "point_id", value: func(update pointImportUpdate) any { return update.PointID }},
	{name: "binding_hash", value: func(update pointImportUpdate) any {
		return util.BindingHash(update.PointID, update.Row.DeviceID, update.Row.BusinessType)
	}},
	{name: "device_id", value: func(update pointImportUpdate) any { return update.Row.DeviceID }},
	{name: "business_type", value: func(update pointImportUpdate) any { return update.Row.BusinessType }},
	{name: "point_type", value: func(update pointImportUpdate) any { return update.PointType }},
	{name: "point_name", value: func(update pointImportUpdate) any { return nullableImportString(update.Row.PointName) }},
	{name: "enable_push", value: func(update pointImportUpdate) any { return update.EnablePush }},
	{name: "description", value: func(update pointImportUpdate) any { return nullableImportString(update.Row.Description) }},
	{name: "ext_1", value: func(update pointImportUpdate) any { return nullableImportString(update.Row.Ext1) }},
	{name: "ext_2", value: func(update pointImportUpdate) any { return nullableImportString(update.Row.Ext2) }},
	{name: "ext_3", value: func(update pointImportUpdate) any { return nullableImportString(update.Row.Ext3) }},
	{name: "ext_4", value: func(update pointImportUpdate) any { return nullableImportString(update.Row.Ext4) }},
	{name: "ext_5", value: func(update pointImportUpdate) any { return nullableImportString(update.Row.Ext5) }},
	{name: "dept_code", value: func(update pointImportUpdate) any { return update.Row.DeptCode }},
}

func updateExistingPointMappings(tx *gorm.DB, updates []pointImportUpdate, operator string, now time.Time) error {
	return batchUpdateByID(tx, &model.IecDevicePointMapping{}, updates,
		func(update pointImportUpdate) string { return update.ID },
		pointImportUpdateColumns, operator, now)
}

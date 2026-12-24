package model

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"zero-service/common/gormx"
	"zero-service/common/iec104/util"

	"github.com/zeromicro/go-zero/core/fx"
	"gorm.io/gorm"
)

const (
	// deviceIDsQueryChunk 单条 IN 查询携带的设备 ID 上限。
	// 超过后按块并行查询，避免一次拼出过长的 IN 列表。
	deviceIDsQueryChunk = 200
	// deviceIDsQueryWorkers 并行查询设备的并发度。
	deviceIDsQueryWorkers = 4
	// deviceKeysQueryWorkers 按站点并行查询设备的并发度。
	deviceKeysQueryWorkers = 4
)

// IecDevice 业务设备实体。
//
// 设计约束：
//   - 设备在站点内唯一，(station, device_id) 是业务唯一键；
//   - 跨站点允许同名 device_id，查询时必须同时带上 station，不能用 device_id 单独定位；
//   - device_name / dept_code 属于设备级属性，由设备管理维护；
//   - 点位映射表只保留 device_id 关联，不再重复设备名称。
//
// __unassigned__ 是未匹配设备的占位值，不是真实设备，不要为其创建设备行。
type IecDevice struct {
	gormx.LegacyStringBaseModel // id / create_time / update_time / delete_time / is_deleted

	CreateUser string `gorm:"column:create_user;size:64;default:'';comment:创建人" json:"create_user"`
	UpdateUser string `gorm:"column:update_user;size:64;default:'';comment:更新人" json:"update_user"`
	// DeptCode 与点位映射表保持一致，放在头部字段区。
	DeptCode string `gorm:"column:dept_code;size:64;not null;default:'';index:idx_iec_device_dept;comment:机构编码" json:"dept_code"`

	Station    string `gorm:"column:station;size:64;not null;default:'';uniqueIndex:uk_iec_device_station_device,priority:1;index:idx_iec_device_station_device_type,priority:1;comment:业务站点标识" json:"station"`
	DeviceId   string `gorm:"column:device_id;size:64;not null;default:'';uniqueIndex:uk_iec_device_station_device,priority:2;comment:设备编号，站点内唯一" json:"device_id"`
	DeviceName string `gorm:"column:device_name;size:128;not null;default:'';comment:设备名称" json:"device_name"`
	// DeviceType 设备类型，业务自定义自由文本（如一次设备、二次装置、采集网关、传感器等），空串表示未分类。
	DeviceType string `gorm:"column:device_type;size:64;not null;default:'';index:idx_iec_device_station_device_type,priority:2;comment:设备类型" json:"device_type"`

	// Points 设备下的点位映射；(station, device_id) 联合关联。
	Points []IecDevicePointMapping `gorm:"foreignKey:Station,DeviceId;references:Station,DeviceId" json:"-"`
}

func (IecDevice) TableName() string { return "iec_device" }

// BeforeSave 统一裁剪空白并校验业务唯一键。
func (m *IecDevice) BeforeSave(tx *gorm.DB) error {
	if m == nil {
		return nil
	}
	m.normalize()
	if err := util.ValidateTopicSegment("station", m.Station, util.StationMaxBytes); err != nil {
		return fmt.Errorf("iec_device: %w", err)
	}
	if err := util.ValidateTopicSegment("device_id", m.DeviceId, util.DeviceIDMaxBytes); err != nil {
		return fmt.Errorf("iec_device: %w", err)
	}
	deviceType, err := util.NormalizeDeviceType(m.DeviceType)
	if err != nil {
		return fmt.Errorf("iec_device: %w", err)
	}
	m.DeviceType = deviceType
	return nil
}

// normalize 裁剪各字段首尾空白，避免同一台设备因空格产生两条记录。
func (m *IecDevice) normalize() {
	m.Station = strings.TrimSpace(m.Station)
	m.DeviceId = strings.TrimSpace(m.DeviceId)
	m.DeviceName = strings.TrimSpace(m.DeviceName)
	m.DeviceType = strings.TrimSpace(m.DeviceType)
	m.DeptCode = strings.TrimSpace(m.DeptCode)
}

// DeviceKey 设备业务唯一键。
type DeviceKey struct {
	Station  string
	DeviceId string
}

// IecDeviceStore 设备实体存储。
type IecDeviceStore struct {
	db *gormx.DB
}

func NewIecDeviceStore(db *gormx.DB) *IecDeviceStore {
	return &IecDeviceStore{db: db}
}

// FindByStationDeviceIDs 按站点批量取设备，返回 device_id 到设备的映射。
//
// 走 uk_iec_device_station_device 联合索引，成本只与设备数相关，
// 与该设备下挂了多少点位无关。
func (s *IecDeviceStore) FindByStationDeviceIDs(ctx context.Context, station string, deviceIDs []string) (map[string]IecDevice, error) {
	station = strings.TrimSpace(station)
	if station == "" || len(deviceIDs) == 0 {
		return map[string]IecDevice{}, nil
	}
	seen := make(map[string]struct{}, len(deviceIDs))
	ids := make([]string, 0, len(deviceIDs))
	for _, deviceID := range deviceIDs {
		deviceID = strings.TrimSpace(deviceID)
		if deviceID == "" {
			continue
		}
		if _, ok := seen[deviceID]; ok {
			continue
		}
		seen[deviceID] = struct{}{}
		ids = append(ids, deviceID)
	}
	if len(ids) == 0 {
		return map[string]IecDevice{}, nil
	}

	if len(ids) <= deviceIDsQueryChunk {
		return s.findByStationDeviceIDs(ctx, station, ids)
	}

	chunks := make([]any, 0, (len(ids)+deviceIDsQueryChunk-1)/deviceIDsQueryChunk)
	for start := 0; start < len(ids); start += deviceIDsQueryChunk {
		end := min(start+deviceIDsQueryChunk, len(ids))
		chunks = append(chunks, ids[start:end])
	}

	var (
		mu       sync.Mutex
		out      = make(map[string]IecDevice, len(ids))
		firstErr error
	)
	fx.Just(chunks...).Parallel(func(item any) {
		items, err := s.findByStationDeviceIDs(ctx, station, item.([]string))
		mu.Lock()
		defer mu.Unlock()
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			return
		}
		for deviceID, device := range items {
			out[deviceID] = device
		}
	}, fx.WithWorkers(deviceIDsQueryWorkers))
	if firstErr != nil {
		return nil, firstErr
	}
	return out, nil
}

// findByStationDeviceIDs 查询单块设备。
func (s *IecDeviceStore) findByStationDeviceIDs(ctx context.Context, station string, ids []string) (map[string]IecDevice, error) {
	var items []IecDevice
	if err := s.db.WithContext(ctx).
		Where("station = ? AND device_id IN ?", station, ids).
		Find(&items).Error; err != nil {
		return nil, err
	}
	out := make(map[string]IecDevice, len(items))
	for _, item := range items {
		out[item.DeviceId] = item
	}
	return out, nil
}

// FindByKeys 按 (station, device_id) 组合批量取设备。
//
// 设备键是联合唯一索引，按站点分组后并行查询：
// 既避免跨站同名设备互相覆盖，也不依赖数据库的行构造器语法。
// 一页结果通常只涉及少量站点，查询次数可控。
func (s *IecDeviceStore) FindByKeys(ctx context.Context, keys []DeviceKey) (map[DeviceKey]IecDevice, error) {
	grouped := make(map[string][]string, len(keys))
	for _, key := range keys {
		station := strings.TrimSpace(key.Station)
		deviceID := strings.TrimSpace(key.DeviceId)
		if station == "" || deviceID == "" {
			continue
		}
		grouped[station] = append(grouped[station], deviceID)
	}
	if len(grouped) == 0 {
		return map[DeviceKey]IecDevice{}, nil
	}

	stations := make([]any, 0, len(grouped))
	for station := range grouped {
		stations = append(stations, station)
	}
	var (
		mu       sync.Mutex
		out      = make(map[DeviceKey]IecDevice, len(keys))
		firstErr error
	)
	fx.Just(stations...).Parallel(func(item any) {
		station := item.(string)
		items, err := s.FindByStationDeviceIDs(ctx, station, grouped[station])
		mu.Lock()
		defer mu.Unlock()
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			return
		}
		for deviceID, device := range items {
			out[DeviceKey{Station: station, DeviceId: deviceID}] = device
		}
	}, fx.WithWorkers(deviceKeysQueryWorkers))
	if firstErr != nil {
		return nil, firstErr
	}
	return out, nil
}

// DeviceBindingStat 站点设备绑定统计（关系库口径）。
type DeviceBindingStat struct {
	DeviceCount      int64 `gorm:"column:device_count"`
	BoundDeviceCount int64 `gorm:"column:bound_device_count"`
}

// CountAll 统计设备表总记录数。
func (s *IecDeviceStore) CountAll(ctx context.Context) (int64, error) {
	var count int64
	if err := s.db.WithContext(ctx).Model(&IecDevice{}).Count(&count).Error; err != nil {
		return 0, err
	}
	return count, nil
}

// CountByStations 按站点统计设备表记录数，返回 station → 设备数。
func (s *IecDeviceStore) CountByStations(ctx context.Context, stationIDs []string) (map[string]int64, error) {
	out := make(map[string]int64, len(stationIDs))
	if len(stationIDs) == 0 {
		return out, nil
	}
	type countRow struct {
		Station string `gorm:"column:station"`
		Cnt     int64  `gorm:"column:cnt"`
	}
	var rows []countRow
	if err := s.db.WithContext(ctx).Model(&IecDevice{}).
		Select("station, COUNT(*) AS cnt").
		Where("station IN ?", stationIDs).
		Group("station").
		Find(&rows).Error; err != nil {
		return nil, err
	}
	for _, row := range rows {
		out[row.Station] = row.Cnt
	}
	return out, nil
}

// GetStationDeviceBindingStat 统计单站点设备总数及至少绑定 1 个点位的设备数。
// device_id 仅在站点内唯一，外层设备查询与子查询均限定同一 station，不跨站匹配。
// 使用 IN 子查询判断绑定关系，避免 LEFT JOIN DISTINCT 子查询在关系库上触发表连接放大。
func (s *IecDeviceStore) GetStationDeviceBindingStat(ctx context.Context, stationID string) (DeviceBindingStat, error) {
	var stat DeviceBindingStat
	boundDeviceIDs := s.db.WithContext(ctx).Model(&IecDevicePointMapping{}).
		Select("device_id").
		Where("station = ? AND device_id <> ?", stationID, util.Unassigned)
	err := s.db.WithContext(ctx).Model(&IecDevice{}).
		Select(
			"COUNT(*) AS device_count, "+
				"COALESCE(SUM(CASE WHEN device_id IN (?) THEN 1 ELSE 0 END), 0) AS bound_device_count",
			boundDeviceIDs,
		).
		Where("station = ?", stationID).
		Find(&stat).Error
	return stat, err
}

// DeviceOption 前端设备下拉项。
type DeviceOption struct {
	// Id 设备主键（UUID v7），仅用于 keyset 游标，不对外返回。
	Id         string    `gorm:"column:id" json:"-"`
	CreateTime time.Time `gorm:"column:create_time" json:"create_time"`
	UpdateTime time.Time `gorm:"column:update_time" json:"update_time"`
	DeptCode   string    `gorm:"column:dept_code" json:"dept_code"`
	// Station 设备所属站点。
	Station string `gorm:"column:station" json:"station"`
	// DeviceId 设备编号，站点内唯一。
	DeviceId string `gorm:"column:device_id" json:"device_id"`
	// DeviceName 设备名称。
	DeviceName string `gorm:"column:device_name" json:"device_name"`
	// DeviceType 设备类型自由文本。
	DeviceType string `gorm:"column:device_type" json:"device_type"`
	// PointCount 关联点位数。
	PointCount int64 `gorm:"column:point_count" json:"point_count"`
}

// ListDevices 分页查询设备项，直接读取 iec_device；deviceIDs 按设备 ID 多选过滤，
// linkIDs / pointIDs 通过关联点位映射表过滤。
// 点位数单独按当前页设备聚合一次，避免 join + group by 的复杂 SQL。
func (s *IecDeviceStore) ListDevices(ctx context.Context, deptCode, station, deviceType string, deviceIDs, linkIDs, pointIDs []string, keyword string, pageNum, pageSize int64) ([]DeviceOption, int64, error) {
	db := s.db.WithContext(ctx).Model(&IecDevice{})
	if deptCode != "" {
		db = db.Where("dept_code = ?", deptCode)
	}
	if station != "" {
		db = db.Where("station = ?", station)
	}
	if deviceType != "" {
		db = db.Where("device_type = ?", deviceType)
	}
	if len(deviceIDs) > 0 {
		db = db.Where("device_id IN ?", deviceIDs)
	}
	if len(linkIDs) > 0 || len(pointIDs) > 0 {
		sub := "SELECT 1 FROM iec_device_point_mapping AS x " +
			"WHERE x.station = iec_device.station AND x.device_id = iec_device.device_id AND x.is_deleted = 0"
		args := make([]any, 0, 2)
		if len(linkIDs) > 0 {
			sub += " AND x.link_id IN ?"
			args = append(args, linkIDs)
		}
		if len(pointIDs) > 0 {
			sub += " AND x.point_id IN ?"
			args = append(args, pointIDs)
		}
		db = db.Where("EXISTS ("+sub+")", args...)
	}
	if keyword != "" {
		like := "%" + strings.TrimSpace(keyword) + "%"
		db = db.Where("device_id LIKE ? OR device_name LIKE ?", like, like)
	}
	var devices []IecDevice
	result, err := gormx.QueryPage(db.Order("station ASC, device_id ASC"), pageNum, pageSize, &devices)
	if err != nil {
		return nil, 0, err
	}
	counts, err := s.countPointsByKeys(ctx, devices)
	if err != nil {
		return nil, 0, err
	}
	options := make([]DeviceOption, 0, len(devices))
	for _, device := range devices {
		options = append(options, DeviceOption{
			Id:         device.Id,
			CreateTime: device.CreateTime,
			UpdateTime: device.UpdateTime,
			DeptCode:   device.DeptCode,
			Station:    device.Station,
			DeviceId:   device.DeviceId,
			DeviceName: device.DeviceName,
			DeviceType: device.DeviceType,
			PointCount: counts[DeviceKey{Station: device.Station, DeviceId: device.DeviceId}],
		})
	}
	return options, result.Total, nil
}

// DeviceListFilter 设备维护分页筛选条件。
type DeviceListFilter struct {
	Station    string
	DeptCode   string
	DeviceId   string
	DeviceType string
	Keyword    string
}

// DeviceRecord 设备维护列表行，附带关联点位数。
type DeviceRecord struct {
	IecDevice
	PointCount int64 `gorm:"column:point_count" json:"point_count"`
}

// Create 创建设备；(station, device_id) 冲突由唯一索引兜底。
func (s *IecDeviceStore) Create(ctx context.Context, device *IecDevice) (*IecDevice, error) {
	if device == nil {
		return nil, fmt.Errorf("iec_device: device 不能为空")
	}
	if err := s.db.WithContext(ctx).Create(device).Error; err != nil {
		return nil, err
	}
	return device, nil
}

// FindOneByID 按主键查询设备。
func (s *IecDeviceStore) FindOneByID(ctx context.Context, id string) (*IecDevice, error) {
	var device IecDevice
	if err := s.db.WithContext(ctx).Where("id = ?", strings.TrimSpace(id)).First(&device).Error; err != nil {
		return nil, err
	}
	return &device, nil
}

// Update 更新设备名称、设备类型与机构；station、device_id 是业务键，不允许修改。
// updateUser 为空时保留原更新人，避免无身份调用把审计字段清空。
func (s *IecDeviceStore) Update(ctx context.Context, id, deviceName, deviceType, deptCode, updateUser string) (*IecDevice, error) {
	device, err := s.FindOneByID(ctx, id)
	if err != nil {
		return nil, err
	}
	normalizedType, err := util.NormalizeDeviceType(deviceType)
	if err != nil {
		return nil, err
	}
	device.DeviceName = strings.TrimSpace(deviceName)
	device.DeviceType = normalizedType
	device.DeptCode = strings.TrimSpace(deptCode)
	if user := strings.TrimSpace(updateUser); user != "" {
		device.UpdateUser = user
	}
	if err := s.db.WithContext(ctx).Save(device).Error; err != nil {
		return nil, err
	}
	return device, nil
}

// Delete 删除设备（软删除）。
// 设备下仍存在点位映射时拒绝删除：删除后点位推送会因设备缺失被丢弃。
// 软删除不会触发审计钩子，这里在删除前单独写 update_user，保留删除操作人。
func (s *IecDeviceStore) Delete(ctx context.Context, id, updateUser string) (*IecDevice, error) {
	device, err := s.FindOneByID(ctx, id)
	if err != nil {
		return nil, err
	}
	count, err := s.CountPoints(ctx, device.Station, device.DeviceId)
	if err != nil {
		return nil, err
	}
	if count > 0 {
		return nil, fmt.Errorf("设备 %s 下还有 %d 个点位，请先解绑", device.DeviceId, count)
	}
	if user := strings.TrimSpace(updateUser); user != "" {
		if err := s.db.WithContext(ctx).Model(device).Update("update_user", user).Error; err != nil {
			return nil, err
		}
		device.UpdateUser = user
	}
	if err := s.db.WithContext(ctx).Delete(device).Error; err != nil {
		return nil, err
	}
	return device, nil
}

// CountPoints 统计设备下的关联点位数。
func (s *IecDeviceStore) CountPoints(ctx context.Context, station, deviceID string) (int64, error) {
	var count int64
	err := s.db.WithContext(ctx).Model(&IecDevicePointMapping{}).
		Where("station = ? AND device_id = ?", station, deviceID).
		Count(&count).Error
	return count, err
}

// PageList 设备维护分页，返回设备及其关联点位数。
func (s *IecDeviceStore) PageList(ctx context.Context, filter DeviceListFilter, page, pageSize int64) ([]DeviceRecord, int64, error) {
	db := s.db.WithContext(ctx).Model(&IecDevice{})
	if station := strings.TrimSpace(filter.Station); station != "" {
		db = db.Where("station = ?", station)
	}
	if deptCode := strings.TrimSpace(filter.DeptCode); deptCode != "" {
		db = db.Where("dept_code = ?", deptCode)
	}
	if deviceID := strings.TrimSpace(filter.DeviceId); deviceID != "" {
		db = db.Where("device_id = ?", deviceID)
	}
	if deviceType := strings.TrimSpace(filter.DeviceType); deviceType != "" {
		db = db.Where("device_type = ?", deviceType)
	}
	if keyword := strings.TrimSpace(filter.Keyword); keyword != "" {
		like := "%" + keyword + "%"
		db = db.Where("device_id LIKE ? OR device_name LIKE ?", like, like)
	}

	var devices []IecDevice
	result, err := gormx.QueryPage(db.Order("station ASC, device_id ASC"), page, pageSize, &devices)
	if err != nil {
		return nil, 0, err
	}
	counts, err := s.countPointsByKeys(ctx, devices)
	if err != nil {
		return nil, 0, err
	}
	records := make([]DeviceRecord, 0, len(devices))
	for _, device := range devices {
		records = append(records, DeviceRecord{
			IecDevice:  device,
			PointCount: counts[DeviceKey{Station: device.Station, DeviceId: device.DeviceId}],
		})
	}
	return records, result.Total, nil
}

// countPointsByKeys 批量统计一组设备的点位数，按站点分组查询，避免行构造器语法。
func (s *IecDeviceStore) countPointsByKeys(ctx context.Context, devices []IecDevice) (map[DeviceKey]int64, error) {
	grouped := make(map[string][]string, len(devices))
	for _, device := range devices {
		if device.Station == "" || device.DeviceId == "" {
			continue
		}
		grouped[device.Station] = append(grouped[device.Station], device.DeviceId)
	}
	type countRow struct {
		DeviceId string `gorm:"column:device_id"`
		Cnt      int64  `gorm:"column:cnt"`
	}
	out := make(map[DeviceKey]int64, len(devices))
	for station, deviceIDs := range grouped {
		var rows []countRow
		if err := s.db.WithContext(ctx).Model(&IecDevicePointMapping{}).
			Select("device_id, COUNT(*) AS cnt").
			Where("station = ? AND device_id IN ?", station, deviceIDs).
			Group("device_id").
			Find(&rows).Error; err != nil {
			return nil, err
		}
		for _, row := range rows {
			out[DeviceKey{Station: station, DeviceId: row.DeviceId}] = row.Cnt
		}
	}
	return out, nil
}

type importingDeviceKey struct {
	station  string
	deviceID string
}

func deviceImportKey(row DeviceImportRow) importingDeviceKey {
	return importingDeviceKey{station: row.Station, deviceID: row.DeviceID}
}

// ImportDevices 批量刷新设备表（切片入口）。
func (s *IecDeviceStore) ImportDevices(ctx context.Context, rows []DeviceImportRow, operator string, progress func(ImportProgress)) (created, updated int64, err error) {
	stats, err := s.ImportDevicesStream(ctx, operator, sliceImportSource(rows), ImportCallbacks{OnProgress: progress})
	return stats.Created, stats.Updated, err
}

// ImportDevicesStream 流式批量刷新设备表：边解析边按 500 行分批 upsert，内存占用与文件行数无关。
// 单行格式错误由解析层回调跳过；每批独立事务提交，数据库写入失败只回滚当前批并保留已提交批次数与统计。
func (s *IecDeviceStore) ImportDevicesStream(ctx context.Context, operator string, source func(emit func(DeviceImportRow) error, reject func(ImportIssue) error) error, callbacks ImportCallbacks) (ImportProgress, error) {
	operator = strings.TrimSpace(operator)
	return importStream(ctx, s.db, source, importStreamOptions[DeviceImportRow, importingDeviceKey]{
		keyOf: deviceImportKey,
		prepare: func(tx *gorm.DB, rows []DeviceImportRow) (map[importingDeviceKey]struct{}, error) {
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
	newDevices := make([]*IecDevice, 0, len(rows))
	updates := make([]deviceImportUpdate, 0, len(rows))
	for _, row := range rows {
		key := deviceImportKey(row)
		if existingDevice, exists := existing[key]; exists {
			existingKeys[key] = struct{}{}
			updates = append(updates, deviceImportUpdate{ID: existingDevice.Id, Row: row})
			continue
		}
		newDevices = append(newDevices, &IecDevice{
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
func loadExistingDevicesForImport(tx *gorm.DB, rows []DeviceImportRow) (map[importingDeviceKey]IecDevice, error) {
	grouped := make(map[string][]string, len(rows))
	for _, row := range rows {
		grouped[row.Station] = append(grouped[row.Station], row.DeviceID)
	}
	out := make(map[importingDeviceKey]IecDevice, len(rows))
	for station, deviceIDs := range grouped {
		for start := 0; start < len(deviceIDs); start += importQueryChunk {
			end := min(start+importQueryChunk, len(deviceIDs))
			var found []IecDevice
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
			var devices []IecDevice
			if err := tx.Model(&IecDevice{}).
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
	return batchUpdateByID(tx, &IecDevice{}, updates,
		func(update deviceImportUpdate) string { return update.ID },
		deviceImportUpdateColumns, operator, now)
}

// deviceExportQuery 构造设备台账导出查询，筛选口径与 ListDevices 保持一致。
func (s *IecDeviceStore) deviceExportQuery(ctx context.Context, filter ExportFilter) *gorm.DB {
	db := s.db.WithContext(ctx).Model(&IecDevice{})
	if deptCode := strings.TrimSpace(filter.DeptCode); deptCode != "" {
		db = db.Where("dept_code = ?", deptCode)
	}
	if station := strings.TrimSpace(filter.Station); station != "" {
		db = db.Where("station = ?", station)
	}
	if deviceType := strings.TrimSpace(filter.DeviceType); deviceType != "" {
		db = db.Where("device_type = ?", deviceType)
	}
	if len(filter.DeviceIDs) > 0 {
		db = db.Where("device_id IN ?", filter.DeviceIDs)
	} else if deviceID := strings.TrimSpace(filter.DeviceID); deviceID != "" {
		db = db.Where("device_id = ?", deviceID)
	}
	if len(filter.LinkIDs) > 0 || len(filter.PointIDs) > 0 {
		// 使用 GORM 模型构建关联子查询，由模型自动追加 is_deleted 过滤并按序绑定参数。
		sub := s.db.WithContext(ctx).Model(&IecDevicePointMapping{}).
			Select("1").
			Where("iec_device_point_mapping.station = iec_device.station").
			Where("iec_device_point_mapping.device_id = iec_device.device_id")
		if len(filter.LinkIDs) > 0 {
			sub = sub.Where("iec_device_point_mapping.link_id IN ?", filter.LinkIDs)
		}
		if len(filter.PointIDs) > 0 {
			sub = sub.Where("iec_device_point_mapping.point_id IN ?", filter.PointIDs)
		}
		db = db.Where("EXISTS (?)", sub)
	}
	if keyword := strings.TrimSpace(filter.Keyword); keyword != "" {
		like := "%" + keyword + "%"
		db = db.Where("device_id LIKE ? OR device_name LIKE ?", like, like)
	}
	return db
}

// CountExport 按筛选条件统计当前未软删除的设备总数（台账导出用）。
func (s *IecDeviceStore) CountExport(ctx context.Context, filter ExportFilter) (int64, error) {
	var count int64
	err := s.deviceExportQuery(ctx, filter).Count(&count).Error
	return count, err
}

// StreamExport 按场站、设备编号升序分批读取设备台账，筛选与软删除条件均由 GORM 模型生成。
// 使用 (station, device_id) 复合游标翻页，避免 OFFSET 深分页，同时保证导出顺序为业务可读顺序。
func (s *IecDeviceStore) StreamExport(ctx context.Context, filter ExportFilter, batchSize int, fn func([]IecDevice) error) error {
	if batchSize <= 0 {
		batchSize = 1000
	}
	var last *IecDevice
	for {
		var rows []IecDevice
		query := s.deviceExportQuery(ctx, filter).
			Order("station ASC, device_id ASC").
			Limit(batchSize)
		if last != nil {
			query = query.Where("(station, device_id) > (?, ?)", last.Station, last.DeviceId)
		}
		if err := query.Find(&rows).Error; err != nil {
			return err
		}
		if len(rows) == 0 {
			return nil
		}
		if err := fn(rows); err != nil {
			return err
		}
		if len(rows) < batchSize {
			return nil
		}
		last = &rows[len(rows)-1]
	}
}

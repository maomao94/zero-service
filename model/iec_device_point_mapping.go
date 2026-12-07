package model

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"zero-service/common/gormx"
	"zero-service/common/iec104/types"
	"zero-service/common/iec104/util"

	"github.com/zeromicro/go-zero/core/collection"
	"gorm.io/gorm"
)

const devicePointMappingCacheExpiration = 24 * time.Hour

// IecDevicePointMapping maps the iec_device_point_mapping table.
//
// 设计约束：
//   - 业务唯一键是 (link_id, coa, ioa)，point_id 由 host/port + coa/ioa 推导；
//   - point_id 允许 NULL：批量导入可以不维护它，首个 ASDU 到达时自动回填；
//   - device_id / business_type 由业务维护，自动建映射时绝不覆盖。
type IecDevicePointMapping struct {
	gormx.LegacyStringBaseModel // id / create_time / update_time / delete_time / is_deleted

	CreateUser string `gorm:"column:create_user;size:64;default:'';comment:创建人" json:"create_user"`
	UpdateUser string `gorm:"column:update_user;size:64;default:'';comment:更新人" json:"update_user"`
	DeptCode   string `gorm:"column:dept_code;size:64;default:'';comment:机构code" json:"dept_code"`

	Station      string         `gorm:"column:station;size:64;not null;default:'';index:idx_iec_device_point_mapping_station;comment:业务站点标识，仅用于筛选" json:"station"`
	LinkKey      string         `gorm:"column:link_key;size:64;not null;default:'';index:idx_iec_device_point_mapping_link_key;comment:链路业务键，用户手动维护的稳定身份锚点，host/port 变更不变" json:"link_key"`
	LinkId       string         `gorm:"column:link_id;size:64;not null;default:'';index:idx_iec_device_point_mapping_link_id;comment:链路技术标识，由 link_key 派生：h + base36(link_key)" json:"link_id"`
	Host         string         `gorm:"column:host;size:64;not null;default:'';index:idx_iec_device_point_mapping_link,priority:1;comment:从站 IP 或域名" json:"host"`
	Port         int            `gorm:"column:port;not null;default:0;index:idx_iec_device_point_mapping_link,priority:2;comment:从站端口" json:"port"`
	PointId      sql.NullString `gorm:"column:point_id;size:80;uniqueIndex:uk_iec_device_point_mapping_point_id;comment:点位全局唯一标识" json:"point_id"`
	Coa          int            `gorm:"column:coa;not null;default:0;uniqueIndex:uk_iec_device_point_mapping_addr,priority:2;comment:与 TDengine coa 对应" json:"coa"`
	Ioa          int            `gorm:"column:ioa;not null;default:0;uniqueIndex:uk_iec_device_point_mapping_addr,priority:3;comment:与 TDengine ioa 对应" json:"ioa"`
	DeviceId     string         `gorm:"column:device_id;size:64;not null;default:'';index:idx_iec_device_point_mapping_device_id;comment:设备编号/ID" json:"device_id"`
	DeviceName   string         `gorm:"column:device_name;size:128;not null;default:'';comment:设备名称" json:"device_name"`
	BusinessType string         `gorm:"column:business_type;size:64;not null;default:'';index:idx_iec_device_point_mapping_business_type;comment:业务类型编码，关联 iec_business_type.code" json:"business_type"`
	EnablePush   int            `gorm:"column:enable_push;not null;default:1;comment:是否允许caller服务推送数据：0-不允许，1-允许" json:"enable_push"`
	Description  sql.NullString `gorm:"column:description;size:256;default:'';comment:备注信息" json:"description"`
	Ext1         sql.NullString `gorm:"column:ext_1;size:64;default:'';comment:扩展字段1，如：alarm, normal, control等，用于主题拆分" json:"ext_1"`
	Ext2         sql.NullString `gorm:"column:ext_2;size:64;default:'';comment:扩展字段2" json:"ext_2"`
	Ext3         sql.NullString `gorm:"column:ext_3;size:64;default:'';comment:扩展字段3" json:"ext_3"`
	Ext4         sql.NullString `gorm:"column:ext_4;size:64;default:'';comment:扩展字段4" json:"ext_4"`
	Ext5         sql.NullString `gorm:"column:ext_5;size:64;default:'';comment:扩展字段5" json:"ext_5"`
}

func (IecDevicePointMapping) TableName() string { return "iec_device_point_mapping" }

// BeforeSave 统一推导 link_id 与 point_id，业务侧维护 link_key（或直接给 link_id）+ coa/ioa。
func (m *IecDevicePointMapping) BeforeSave(tx *gorm.DB) error {
	m.normalizeAddr()
	return nil
}

func (m *IecDevicePointMapping) normalizeAddr() {
	if m == nil {
		return
	}
	m.Host = strings.TrimSpace(m.Host)
	m.LinkKey = strings.TrimSpace(m.LinkKey)
	m.LinkId = strings.TrimSpace(m.LinkId)
	// link_id 由 link_key 派生；只提供 link_key 时补齐 link_id，不再由 host/port 计算。
	if m.LinkId == "" && m.LinkKey != "" {
		m.LinkId = util.LinkIDFromKey(m.LinkKey)
	}
	if m.LinkId != "" && m.Coa >= 0 && m.Ioa >= 0 {
		if pointID := util.PointID(m.LinkId, uint32(m.Coa), int64(m.Ioa)); pointID != "" {
			m.PointId = sql.NullString{String: pointID, Valid: true}
		}
	}
}

// PointMappingSeed 首个 ASDU 到达时用于补建映射的最小信息。
type PointMappingSeed struct {
	Station string
	LinkKey string
	LinkId  string
	Host    string
	Port    int
	Coa     int
	Ioa     int
	PointId string
}

// DevicePointMappingFilter 分页筛选条件。
type DevicePointMappingFilter struct {
	Station      string
	LinkKey      string
	LinkId       string
	Host         string
	Port         int64
	PointId      string
	Coa          int64
	DeviceId     string
	BusinessType string
	DeptCode     string
	// Keyword 点位 ID / 设备 ID / 设备名称模糊匹配。
	Keyword string
}

// DeviceOption 前端设备下拉项。
type DeviceOption struct {
	DeviceId   string `gorm:"column:device_id" json:"device_id"`
	DeviceName string `gorm:"column:device_name" json:"device_name"`
	PointCount int64  `gorm:"column:point_count" json:"point_count"`
	// MaxId 分组内最大主键（UUID v7），仅用于 keyset 游标，不对外返回。
	MaxId string `gorm:"column:max_id" json:"-"`
}

type DevicePointMappingStore struct {
	db    *gormx.DB
	cache *collection.Cache
}

func NewDevicePointMappingStore(db *gormx.DB) *DevicePointMappingStore {
	pmc, _ := collection.NewCache(devicePointMappingCacheExpiration, collection.WithName("pm-cache"))
	return &DevicePointMappingStore{db: db, cache: pmc}
}

func (s *DevicePointMappingStore) FindOne(ctx context.Context, id int64) (*IecDevicePointMapping, error) {
	var mapping IecDevicePointMapping
	err := s.db.WithContext(ctx).Where("id = ?", id).First(&mapping).Error
	if err != nil {
		return nil, err
	}
	return &mapping, nil
}

func (s *DevicePointMappingStore) FindOneByPointID(ctx context.Context, pointID string) (*IecDevicePointMapping, error) {
	var mapping IecDevicePointMapping
	err := s.db.WithContext(ctx).
		Where("point_id = ?", pointID).
		First(&mapping).Error
	if err != nil {
		return nil, err
	}
	return &mapping, nil
}

func (s *DevicePointMappingStore) FindOneByAddr(ctx context.Context, linkID string, coa, ioa int) (*IecDevicePointMapping, error) {
	var mapping IecDevicePointMapping
	err := s.db.WithContext(ctx).
		Where("link_id = ? AND coa = ? AND ioa = ?", linkID, coa, ioa).
		First(&mapping).Error
	if err != nil {
		return nil, err
	}
	return &mapping, nil
}

func (s *DevicePointMappingStore) FindPage(ctx context.Context, filter DevicePointMappingFilter, page, pageSize int64) ([]IecDevicePointMapping, int64, error) {
	db := s.db.WithContext(ctx).Model(&IecDevicePointMapping{})
	if filter.Station != "" {
		db = db.Where("station = ?", filter.Station)
	}
	if filter.LinkKey != "" {
		db = db.Where("link_key = ?", filter.LinkKey)
	}
	if filter.LinkId != "" {
		db = db.Where("link_id = ?", filter.LinkId)
	}
	if filter.Host != "" {
		db = db.Where("host = ?", filter.Host)
	}
	if filter.Port > 0 {
		db = db.Where("port = ?", filter.Port)
	}
	if filter.PointId != "" {
		db = db.Where("point_id = ?", filter.PointId)
	}
	if filter.Coa > 0 {
		db = db.Where("coa = ?", filter.Coa)
	}
	if filter.DeviceId != "" {
		db = db.Where("device_id = ?", filter.DeviceId)
	}
	if filter.BusinessType != "" {
		db = db.Where("business_type = ?", filter.BusinessType)
	}
	if filter.DeptCode != "" {
		db = db.Where("dept_code = ?", filter.DeptCode)
	}
	if filter.Keyword != "" {
		like := "%" + strings.TrimSpace(filter.Keyword) + "%"
		db = db.Where("point_id LIKE ? OR device_id LIKE ? OR device_name LIKE ?", like, like, like)
	}

	var mappings []IecDevicePointMapping
	result, err := gormx.QueryPage(db.Order("id DESC"), page, pageSize, &mappings)
	if err != nil {
		return nil, 0, err
	}
	return mappings, result.Total, nil
}

// ListDevices 分页汇总设备下拉项，只返回 device_id 非空的映射。
// 以分组内最大主键 id（UUID v7，时间有序）做 keyset 游标，不依赖业务 device_id 的排序。
func (s *DevicePointMappingStore) ListDevices(ctx context.Context, deptCode, station, linkID, keyword string, pageSize int, cursor string) ([]DeviceOption, string, error) {
	db := s.db.WithContext(ctx).Model(&IecDevicePointMapping{}).
		Select("device_id, MAX(device_name) AS device_name, COUNT(*) AS point_count, MAX(id) AS max_id").
		Where("device_id <> ''")
	if deptCode != "" {
		db = db.Where("dept_code = ?", deptCode)
	}
	if station != "" {
		db = db.Where("station = ?", station)
	}
	if linkID != "" {
		db = db.Where("link_id = ?", linkID)
	}
	if keyword != "" {
		like := "%" + strings.TrimSpace(keyword) + "%"
		db = db.Where("device_id LIKE ? OR device_name LIKE ?", like, like)
	}
	if cursor != "" {
		db = db.Having("MAX(id) > ?", cursor)
	}
	options := make([]DeviceOption, 0, pageSize+1)
	if err := db.Group("device_id").Order("max_id ASC").Limit(pageSize + 1).Scan(&options).Error; err != nil {
		return nil, "", err
	}
	hasMore := len(options) > pageSize
	if hasMore {
		options = options[:pageSize]
	}
	next := ""
	if hasMore && len(options) > 0 {
		next = options[len(options)-1].MaxId
	}
	return options, next, nil
}

// StationStat 站点目录聚合：链路数与点位数（关系库口径）。
type StationStat struct {
	StationId  string `gorm:"column:station_id" json:"station_id"`
	LinkCount  int64  `gorm:"column:link_count" json:"link_count"`
	PointCount int64  `gorm:"column:point_count" json:"point_count"`
}

// LinkStat 装置目录聚合：链路业务键与技术标识、点位数（关系库口径）。
type LinkStat struct {
	StationId  string `gorm:"column:station_id" json:"station_id"`
	LinkKey    string `gorm:"column:link_key" json:"link_key"`
	LinkId     string `gorm:"column:link_id" json:"link_id"`
	PointCount int64  `gorm:"column:point_count" json:"point_count"`
}

// ListStationStats 按站点聚合链路数与点位数，仅统计已配置 station 的映射。
func (s *DevicePointMappingStore) ListStationStats(ctx context.Context, stationID string) ([]StationStat, error) {
	db := s.db.WithContext(ctx).Model(&IecDevicePointMapping{}).
		Select("station AS station_id, COUNT(DISTINCT link_key) AS link_count, COUNT(*) AS point_count").
		Where("station <> ''")
	if stationID != "" {
		db = db.Where("station = ?", stationID)
	}
	var stats []StationStat
	if err := db.Group("station").Order("station").Scan(&stats).Error; err != nil {
		return nil, err
	}
	return stats, nil
}

// ListLinkStats 按站点 + link_key + link_id 聚合点位数，仅统计已配置 station 与 link_key 的映射。
func (s *DevicePointMappingStore) ListLinkStats(ctx context.Context, stationID, linkKey string) ([]LinkStat, error) {
	db := s.db.WithContext(ctx).Model(&IecDevicePointMapping{}).
		Select("station AS station_id, link_key, link_id, COUNT(*) AS point_count").
		Where("station <> ''").Where("link_key <> ''")
	if stationID != "" {
		db = db.Where("station = ?", stationID)
	}
	if linkKey != "" {
		db = db.Where("link_key = ?", linkKey)
	}
	var stats []LinkStat
	if err := db.Group("station").Group("link_key").Group("link_id").Order("station").Order("link_key").Scan(&stats).Error; err != nil {
		return nil, err
	}
	return stats, nil
}

// EnsureByAddr 首次 ASDU 到达时补建映射。
//
// 语义：
//   - 已存在：只补空字段（point_id/host/port/station），绝不覆盖 device_id/business_type/enable_push；
//   - 不存在：创建 enable_push=1 的空映射；
//   - 并发：依赖 (link_id, coa, ioa) 唯一键，重复创建后回查。
func (s *DevicePointMappingStore) EnsureByAddr(ctx context.Context, seed PointMappingSeed) (*IecDevicePointMapping, error) {
	linkID := strings.TrimSpace(seed.LinkId)
	linkKey := strings.TrimSpace(seed.LinkKey)
	host := strings.TrimSpace(seed.Host)
	// link_id 由 link_key 派生；不再由 host/port 计算。
	if linkID == "" && linkKey != "" {
		linkID = util.LinkIDFromKey(linkKey)
	}
	if linkID == "" || !util.ValidLinkID(linkID) {
		return nil, fmt.Errorf("invalid link_id %q (link_key %q)", linkID, linkKey)
	}
	pointID := strings.TrimSpace(seed.PointId)
	if pointID == "" {
		pointID = util.PointID(linkID, uint32(seed.Coa), int64(seed.Ioa))
	}
	if !util.ValidPointID(pointID) {
		return nil, fmt.Errorf("invalid point_id %q (coa=%d ioa=%d)", pointID, seed.Coa, seed.Ioa)
	}

	queryCtx := gormx.WithoutSQLTrace(gormx.WithoutRecordNotFound(ctx))
	existing, err := s.FindOneByAddr(queryCtx, linkID, seed.Coa, seed.Ioa)
	if err == nil {
		s.patchEmpty(ctx, existing, seed, linkID, pointID)
		s.cacheSet(existing)
		return existing, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}

	mapping := &IecDevicePointMapping{
		Station:      seed.Station,
		LinkKey:      linkKey,
		LinkId:       linkID,
		Host:         host,
		Port:         seed.Port,
		PointId:      sql.NullString{String: pointID, Valid: true},
		Coa:          seed.Coa,
		Ioa:          seed.Ioa,
		DeviceId:     "",
		DeviceName:   "",
		BusinessType: "",
		EnablePush:   1,
	}
	if err := s.db.WithContext(ctx).Create(mapping).Error; err != nil {
		// 并发下另一个协程可能已经插入，回查后按已存在处理。
		if again, findErr := s.FindOneByAddr(queryCtx, linkID, seed.Coa, seed.Ioa); findErr == nil {
			s.patchEmpty(ctx, again, seed, linkID, pointID)
			s.cacheSet(again)
			return again, nil
		}
		return nil, err
	}
	s.cacheSet(mapping)
	return mapping, nil
}

func (s *DevicePointMappingStore) patchEmpty(ctx context.Context, mapping *IecDevicePointMapping, seed PointMappingSeed, linkID, pointID string) {
	if mapping == nil {
		return
	}
	updates := map[string]any{}
	if !mapping.PointId.Valid || mapping.PointId.String == "" {
		updates["point_id"] = pointID
		mapping.PointId = sql.NullString{String: pointID, Valid: true}
	}
	if mapping.Host == "" && seed.Host != "" {
		updates["host"] = seed.Host
		mapping.Host = seed.Host
	}
	if mapping.Port == 0 && seed.Port > 0 {
		updates["port"] = seed.Port
		mapping.Port = seed.Port
	}
	if mapping.Station == "" && seed.Station != "" {
		updates["station"] = seed.Station
		mapping.Station = seed.Station
	}
	if mapping.LinkKey == "" && seed.LinkKey != "" {
		updates["link_key"] = seed.LinkKey
		mapping.LinkKey = seed.LinkKey
	}
	if mapping.LinkId == "" && linkID != "" {
		updates["link_id"] = linkID
		mapping.LinkId = linkID
	}
	if len(updates) == 0 {
		return
	}
	if err := s.db.WithContext(ctx).Model(mapping).Updates(updates).Error; err != nil {
		// 补字段失败不阻断推送；下次 ASDU 或人工修复即可。
		return
	}
}

func (s *DevicePointMappingStore) RemoveCache(ctx context.Context, keys ...string) error {
	for _, key := range keys {
		s.cache.Del(key)
	}
	return nil
}

func (s *DevicePointMappingStore) GetCache(ctx context.Context, key string) (any, bool) {
	return s.cache.Get(key)
}

func (s *DevicePointMappingStore) GenerateCacheKey(pointID string) string {
	return "pm:" + pointID
}

// FindCacheOneByPointID 查询点位映射缓存。
//
// 命中直接返回；未命中回源一次，只有查到有效映射才写缓存。
// 不缓存“未找到”，否则首次冷启动查不到后，后续新增/修正映射在进程重启前都不会生效。
func (s *DevicePointMappingStore) FindCacheOneByPointID(ctx context.Context, pointID string) (*IecDevicePointMapping, bool, error) {
	if pointID == "" {
		return nil, false, nil
	}
	key := s.GenerateCacheKey(pointID)
	if val, ok := s.cache.Get(key); ok {
		if entry, ok := val.(CacheEntry[IecDevicePointMapping]); ok && entry.Valid {
			data := entry.Data
			return &data, true, nil
		}
	}

	queryCtx := gormx.WithoutSQLTrace(gormx.WithoutRecordNotFound(ctx))
	mapping, err := s.FindOneByPointID(queryCtx, pointID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, false, nil
		}
		return nil, false, err
	}
	s.cacheSet(mapping)
	return mapping, true, nil
}

func (s *DevicePointMappingStore) cacheSet(mapping *IecDevicePointMapping) {
	if mapping == nil || !mapping.PointId.Valid || mapping.PointId.String == "" {
		return
	}
	s.cache.Set(s.GenerateCacheKey(mapping.PointId.String), CacheEntry[IecDevicePointMapping]{
		Data:  *mapping,
		Valid: true,
	})
}

func (m *IecDevicePointMapping) ToPointMapping() *types.PointMapping {
	if m == nil {
		return nil
	}
	return &types.PointMapping{
		DeviceId:     m.DeviceId,
		DeviceName:   m.DeviceName,
		BusinessType: m.BusinessType,
		Ext1:         m.Ext1.String,
		Ext2:         m.Ext2.String,
		Ext3:         m.Ext3.String,
		Ext4:         m.Ext4.String,
		Ext5:         m.Ext5.String,
	}
}

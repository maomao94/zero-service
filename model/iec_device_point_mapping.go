package model

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"zero-service/common/gormx"
	"zero-service/common/iec104/types"
	"zero-service/common/iec104/util"
	"zero-service/common/tool"

	"github.com/zeromicro/go-zero/core/collection"
	"github.com/zeromicro/go-zero/core/fx"
	"gorm.io/gorm"
)

const (
	devicePointMappingCacheExpiration = 24 * time.Hour
	pointMappingCacheKeyPrefix        = "pm:"
)

// IecDevicePointMapping maps the iec_device_point_mapping table.
//
// 设计约束：
//   - 业务唯一键是 (link_id, coa, ioa)，point_id 由 link_id + coa/ioa 推导且必填；
//   - device_id / business_type 由业务维护，自动建映射时绝不覆盖。
type IecDevicePointMapping struct {
	gormx.LegacyStringBaseModel // id / create_time / update_time / delete_time / is_deleted

	CreateUser string `gorm:"column:create_user;size:64;default:'';comment:创建人" json:"create_user"`
	UpdateUser string `gorm:"column:update_user;size:64;default:'';comment:更新人" json:"update_user"`
	DeptCode   string `gorm:"column:dept_code;size:64;default:'';comment:机构code" json:"dept_code"`

	Station      string `gorm:"column:station;size:64;not null;index:idx_iec_device_point_mapping_station;index:idx_iec_device_point_mapping_station_binding,priority:1;comment:业务站点标识，必填，仅用于筛选" json:"station"`
	LinkKey      string `gorm:"column:link_key;size:64;not null;index:idx_iec_device_point_mapping_link_key;index:idx_iec_device_point_mapping_station_binding,priority:2;comment:链路业务键，必填，用户手动维护的稳定身份锚点，host/port 变更不变" json:"link_key"`
	LinkId       string `gorm:"column:link_id;size:64;not null;uniqueIndex:uk_iec_device_point_mapping_addr,priority:1;index:idx_iec_device_point_mapping_link_id;index:idx_iec_device_point_mapping_station_binding,priority:3;comment:链路技术标识，必填，由 link_key 派生：h + base36(link_key)" json:"link_id"`
	Host         string `gorm:"column:host;size:64;not null;index:idx_iec_device_point_mapping_link,priority:1;comment:从站 IP 或域名，必填" json:"host"`
	Port         int    `gorm:"column:port;not null;index:idx_iec_device_point_mapping_link,priority:2;comment:从站端口，必填，范围 1-65535" json:"port"`
	PointId      string `gorm:"column:point_id;size:80;not null;uniqueIndex:uk_iec_device_point_mapping_point_id;comment:点位全局唯一标识" json:"point_id"`
	Coa          int    `gorm:"column:coa;not null;default:0;uniqueIndex:uk_iec_device_point_mapping_addr,priority:2;comment:与 TDengine coa 对应" json:"coa"`
	Ioa          int    `gorm:"column:ioa;not null;default:0;uniqueIndex:uk_iec_device_point_mapping_addr,priority:3;comment:与 TDengine ioa 对应" json:"ioa"`
	DeviceId     string `gorm:"column:device_id;size:64;not null;default:'__unassigned__';index:idx_iec_device_point_mapping_device_id;index:idx_iec_device_point_mapping_station_binding,priority:4;comment:设备编号/ID，未配置时落 __unassigned__" json:"device_id"`
	BusinessType string `gorm:"column:business_type;size:64;not null;default:'__unassigned__';index:idx_iec_device_point_mapping_business_type;comment:业务类型编码，关联 iec_business_type.code，未配置时落 __unassigned__" json:"business_type"`
	// PointType 点位类型，与消息体 pointType 同一套编号；首次 ASDU 到达初始化映射时写入。
	PointType int `gorm:"column:point_type;not null;default:0;index:idx_iec_device_point_mapping_point_type;comment:点位类型（业务汇总分类），与消息体 pointType 同一套编号，0 表示未指定" json:"point_type"`
	// PointName 点位名称，通过点位维护接口（UpdatePointMapping）维护。
	// 仅存关系库，不落时序库：改名属于常态，写快照会让同一份历史数据前后名称不一致。
	PointName   sql.NullString `gorm:"column:point_name;size:128;comment:点位名称，监控平台维护" json:"point_name"`
	EnablePush  int            `gorm:"column:enable_push;not null;default:1;comment:是否允许caller服务推送数据：0-不允许，1-允许" json:"enable_push"`
	Description sql.NullString `gorm:"column:description;size:256;default:'';comment:备注信息" json:"description"`
	Ext1        sql.NullString `gorm:"column:ext_1;size:64;default:'';comment:扩展字段1，如：alarm, normal, control等，用于主题拆分" json:"ext_1"`
	Ext2        sql.NullString `gorm:"column:ext_2;size:64;default:'';comment:扩展字段2" json:"ext_2"`
	Ext3        sql.NullString `gorm:"column:ext_3;size:64;default:'';comment:扩展字段3" json:"ext_3"`
	Ext4        sql.NullString `gorm:"column:ext_4;size:64;default:'';comment:扩展字段4" json:"ext_4"`
	Ext5        sql.NullString `gorm:"column:ext_5;size:64;default:'';comment:扩展字段5" json:"ext_5"`

	// Device 所属设备；(station, device_id) 联合关联。
	// 设备名称、机构等属性统一从设备表读取，映射表不再冗余存储。
	Device *IecDevice `gorm:"foreignKey:Station,DeviceId;references:Station,DeviceId" json:"-"`
}

func (m *IecDevicePointMapping) TableName() string { return "iec_device_point_mapping" }

// HasDeviceConfigured 判断点位是否已绑定业务设备。
// device_id 为空或 __unassigned__ 表示未配置设备，允许直接推送。
func (m *IecDevicePointMapping) HasDeviceConfigured() bool {
	if m == nil {
		return false
	}
	deviceID := strings.TrimSpace(m.DeviceId)
	return deviceID != "" && deviceID != util.Unassigned
}

// BeforeCreate 统一裁剪字段、推导 link_id/point_id、补齐设备/业务类型默认值并校验必填字段。
// 创建专属逻辑放在 BeforeCreate，避免 Updates(map) 触发的 BeforeSave 对零值模型执行无效处理。
func (m *IecDevicePointMapping) BeforeCreate(tx *gorm.DB) error {
	if m == nil {
		return nil
	}
	if err := m.LegacyStringBaseModel.BeforeCreate(tx); err != nil {
		return err
	}
	m.normalizeAddr()
	m.PointName = NullableString(m.PointName.String)
	m.applyAssignmentDefaults()
	if err := util.ValidateTopicSegment("station", m.Station, util.StationMaxBytes); err != nil {
		return fmt.Errorf("iec_device_point_mapping: %w", err)
	}
	if err := util.ValidateTopicSegment("device_id", m.DeviceId, util.DeviceIDMaxBytes); err != nil {
		return fmt.Errorf("iec_device_point_mapping: %w", err)
	}
	if m.LinkKey == "" {
		return fmt.Errorf("iec_device_point_mapping: link_key 不能为空")
	}
	if !util.ValidLinkID(m.LinkId) {
		return fmt.Errorf("iec_device_point_mapping: link_id 不合法: %q", m.LinkId)
	}
	if !util.ValidPointID(m.PointId) {
		return fmt.Errorf("iec_device_point_mapping: point_id 不合法: %q", m.PointId)
	}
	if err := validateMappingHost(m.Host); err != nil {
		return err
	}
	if err := validateMappingPort(m.Port); err != nil {
		return err
	}
	return nil
}

func validateMappingHost(host string) error {
	host = strings.TrimSpace(host)
	if host == "" {
		return fmt.Errorf("iec_device_point_mapping: host 不能为空")
	}
	if len(host) > util.HostMaxBytes {
		return fmt.Errorf("iec_device_point_mapping: host 长度不能超过 %d 字节", util.HostMaxBytes)
	}
	return nil
}

func validateMappingPort(port int) error {
	if port < 1 || port > 65535 {
		return fmt.Errorf("iec_device_point_mapping: port 超出范围 [1, 65535]: %d", port)
	}
	return nil
}

func (m *IecDevicePointMapping) normalizeAddr() {
	if m == nil {
		return
	}
	m.Station = strings.TrimSpace(m.Station)
	m.Host = strings.TrimSpace(m.Host)
	m.LinkKey = strings.TrimSpace(m.LinkKey)
	m.LinkId = strings.TrimSpace(m.LinkId)
	// link_id 由 link_key 派生；只提供 link_key 时补齐 link_id，不再由 host/port 计算。
	if m.LinkId == "" && m.LinkKey != "" {
		m.LinkId = util.LinkIDFromKey(m.LinkKey)
	}
	if m.LinkId != "" && m.Coa >= 0 && m.Ioa >= 0 {
		if pointID := util.PointID(m.LinkId, uint32(m.Coa), int64(m.Ioa)); pointID != "" {
			m.PointId = pointID
		}
	}
}

// applyAssignmentDefaults 将未配置的设备/业务类型补齐为 __unassigned__，
// 与 TDengine tag_device_id / tag_business_type 的口径保持一致。
func (m *IecDevicePointMapping) applyAssignmentDefaults() {
	if m == nil {
		return
	}
	if strings.TrimSpace(m.DeviceId) == "" {
		m.DeviceId = util.Unassigned
	}
	if strings.TrimSpace(m.BusinessType) == "" {
		m.BusinessType = util.Unassigned
	}
}

// PointMappingSeed 首个 ASDU 到达时用于补建映射的最小信息。
type PointMappingSeed struct {
	Station   string
	LinkKey   string
	LinkId    string
	Host      string
	Port      int
	Coa       int
	Ioa       int
	PointId   string
	PointType int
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
	// LinkIds 装置（链路）技术标识多选，优先级高于 LinkId / LinkKey。
	LinkIds []string
	// DeviceIds 设备 ID 多选，优先级高于 DeviceId。
	DeviceIds []string
	// PointIds 点位 ID 多选，优先级高于 Keyword。
	PointIds []string
	// PointTypes 点位类型多选，空表示不过滤。
	PointTypes []int
}

type DevicePointMappingStore struct {
	db    *gormx.DB
	cache *collection.Cache
}

func NewDevicePointMappingStore(db *gormx.DB) *DevicePointMappingStore {
	pmc, _ := collection.NewCache(devicePointMappingCacheExpiration, collection.WithName("pm-cache"))
	return &DevicePointMappingStore{db: db, cache: pmc}
}

func (s *DevicePointMappingStore) FindOne(ctx context.Context, id string) (*IecDevicePointMapping, error) {
	var mapping IecDevicePointMapping
	err := s.db.WithContext(ctx).Preload("Device").Where("id = ?", id).First(&mapping).Error
	if err != nil {
		return nil, err
	}
	return &mapping, nil
}

func (s *DevicePointMappingStore) FindOneByPointID(ctx context.Context, pointID string) (*IecDevicePointMapping, error) {
	var mapping IecDevicePointMapping
	err := s.db.WithContext(ctx).
		Preload("Device").
		Where("point_id = ?", pointID).
		First(&mapping).Error
	if err != nil {
		return nil, err
	}
	return &mapping, nil
}

const (
	// pointIDsQueryChunk 单条 IN 查询携带的点位 ID 上限。
	// 超过后按块并行查询，避免一次拼出过长的 IN 列表。
	pointIDsQueryChunk = 200
	// pointIDsQueryWorkers 并行查询点位映射的并发度。
	pointIDsQueryWorkers = 4
)

// FindPointNamesByPointIDs 按点位 ID 批量查询点位名称，返回 point_id → point_name。
//
// 点位名称只存关系库映射表；空 ID 与重复 ID 会先被过滤，未配置名称的点位
// 不出现在结果中，调用方按空字符串处理即可。点位 ID 较多时用 go-zero stream
// 按块并行查询，块间结果合并后一次返回。
func (s *DevicePointMappingStore) FindPointNamesByPointIDs(ctx context.Context, pointIDs []string) (map[string]string, error) {
	out := make(map[string]string, len(pointIDs))
	if len(pointIDs) == 0 {
		return out, nil
	}
	seen := make(map[string]struct{}, len(pointIDs))
	ids := make([]string, 0, len(pointIDs))
	for _, pointID := range pointIDs {
		pointID = strings.TrimSpace(pointID)
		if pointID == "" {
			continue
		}
		if _, ok := seen[pointID]; ok {
			continue
		}
		seen[pointID] = struct{}{}
		ids = append(ids, pointID)
	}
	if len(ids) == 0 {
		return out, nil
	}

	if len(ids) <= pointIDsQueryChunk {
		rows, err := s.findPointNamesByPointIDs(ctx, ids)
		if err != nil {
			return nil, err
		}
		mergePointNames(out, rows)
		return out, nil
	}

	chunks := make([]any, 0, (len(ids)+pointIDsQueryChunk-1)/pointIDsQueryChunk)
	for start := 0; start < len(ids); start += pointIDsQueryChunk {
		end := min(start+pointIDsQueryChunk, len(ids))
		chunks = append(chunks, ids[start:end])
	}

	var (
		mu       sync.Mutex
		firstErr error
	)
	fx.Just(chunks...).Parallel(func(item any) {
		rows, err := s.findPointNamesByPointIDs(ctx, item.([]string))
		mu.Lock()
		defer mu.Unlock()
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			return
		}
		mergePointNames(out, rows)
	}, fx.WithWorkers(pointIDsQueryWorkers))
	if firstErr != nil {
		return nil, firstErr
	}
	return out, nil
}

// findPointNamesByPointIDs 查询单块点位名称。
func (s *DevicePointMappingStore) findPointNamesByPointIDs(ctx context.Context, ids []string) ([]IecDevicePointMapping, error) {
	var rows []IecDevicePointMapping
	if err := s.db.WithContext(ctx).
		Select("point_id", "point_name").
		Where("point_id IN ?", ids).
		Find(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

// mergePointNames 把批量查询结果合入 point_id → point_name，忽略无 point_id 的行。
func mergePointNames(dst map[string]string, rows []IecDevicePointMapping) {
	for i := range rows {
		if rows[i].PointId != "" {
			dst[rows[i].PointId] = rows[i].PointName.String
		}
	}
}

func (s *DevicePointMappingStore) FindOneByAddr(ctx context.Context, linkID string, coa, ioa int) (*IecDevicePointMapping, error) {
	var mapping IecDevicePointMapping
	err := s.db.WithContext(ctx).
		Preload("Device").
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
	// LinkIds 优先级高于 LinkKey / LinkId
	if len(filter.LinkIds) > 0 {
		db = db.Where("link_id IN ?", filter.LinkIds)
	} else if filter.LinkKey != "" {
		db = db.Where("link_key = ?", filter.LinkKey)
	} else if filter.LinkId != "" {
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
	// DeviceIds 优先级高于 DeviceId
	if len(filter.DeviceIds) > 0 {
		db = db.Where("device_id IN ?", filter.DeviceIds)
	} else if filter.DeviceId != "" {
		db = db.Where("device_id = ?", filter.DeviceId)
	}
	if filter.BusinessType != "" {
		db = db.Where("business_type = ?", filter.BusinessType)
	}
	if len(filter.PointTypes) > 0 {
		db = db.Where("point_type IN ?", filter.PointTypes)
	}
	if filter.DeptCode != "" {
		db = db.Where("dept_code = ?", filter.DeptCode)
	}
	// PointIds 优先级高于 Keyword
	if len(filter.PointIds) > 0 {
		db = db.Where("point_id IN ?", filter.PointIds)
	} else if filter.Keyword != "" {
		like := "%" + strings.TrimSpace(filter.Keyword) + "%"
		db = db.Where("point_id LIKE ? OR point_name LIKE ? OR device_id LIKE ? OR EXISTS ("+
			"SELECT 1 FROM iec_device AS d WHERE d.station = iec_device_point_mapping.station "+
			"AND d.device_id = iec_device_point_mapping.device_id AND d.device_name LIKE ?)", like, like, like, like)
	}

	var mappings []IecDevicePointMapping
	result, err := gormx.QueryPage(db.Preload("Device").Order("id DESC"), page, pageSize, &mappings)
	if err != nil {
		return nil, 0, err
	}
	return mappings, result.Total, nil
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
		Select("station AS station_id, COUNT(DISTINCT link_key) AS link_count, COUNT(*) AS point_count")
	if stationID != "" {
		db = db.Where("station = ?", stationID)
	}
	var stats []StationStat
	if err := db.Group("station").Order("station").Find(&stats).Error; err != nil {
		return nil, err
	}
	return stats, nil
}

// ListLinkStats 按站点 + link_key + link_id 聚合点位数，仅统计已配置 station 与 link_key 的映射。
func (s *DevicePointMappingStore) ListLinkStats(ctx context.Context, stationID, linkKey string) ([]LinkStat, error) {
	db := s.db.WithContext(ctx).Model(&IecDevicePointMapping{}).
		Select("station AS station_id, link_key, link_id, COUNT(*) AS point_count")
	if stationID != "" {
		db = db.Where("station = ?", stationID)
	}
	if linkKey != "" {
		db = db.Where("link_key = ?", linkKey)
	}
	var stats []LinkStat
	if err := db.Group("station").Group("link_key").Group("link_id").Order("station").Order("link_key").Find(&stats).Error; err != nil {
		return nil, err
	}
	return stats, nil
}

// StationBindingStat 站点绑定统计（关系库口径）。
type StationBindingStat struct {
	LinkCount                     int64 `gorm:"column:link_count"`
	PointCount                    int64 `gorm:"column:point_count"`
	BoundPointCount               int64 `gorm:"column:bound_point_count"`
	UnboundPointCount             int64 `gorm:"column:unbound_point_count"`
	BusinessTypeBoundPointCount   int64 `gorm:"column:business_type_bound_point_count"`
	BusinessTypeUnboundPointCount int64 `gorm:"column:business_type_unbound_point_count"`
}

// GetStationBindingStat 统计单站点下的链路数与点位绑定计数。
// stationID 必须非空，避免退化为全库聚合。
func (s *DevicePointMappingStore) GetStationBindingStat(ctx context.Context, stationID string) (StationBindingStat, error) {
	var stat StationBindingStat
	err := s.db.WithContext(ctx).Model(&IecDevicePointMapping{}).
		Select(
			"COUNT(DISTINCT link_key) AS link_count, "+
				"COUNT(*) AS point_count, "+
				"COALESCE(SUM(CASE WHEN device_id <> ? THEN 1 ELSE 0 END), 0) AS bound_point_count, "+
				"COALESCE(SUM(CASE WHEN device_id = ? THEN 1 ELSE 0 END), 0) AS unbound_point_count, "+
				"COALESCE(SUM(CASE WHEN business_type <> ? THEN 1 ELSE 0 END), 0) AS business_type_bound_point_count, "+
				"COALESCE(SUM(CASE WHEN business_type = ? THEN 1 ELSE 0 END), 0) AS business_type_unbound_point_count",
			util.Unassigned, util.Unassigned, util.Unassigned, util.Unassigned,
		).
		Where("station = ?", stationID).
		Find(&stat).Error
	return stat, err
}

// LinkBindingStat 装置绑定统计（关系库口径）。
type LinkBindingStat struct {
	StationId                     string `gorm:"column:station_id"`
	LinkKey                       string `gorm:"column:link_key"`
	LinkId                        string `gorm:"column:link_id"`
	Host                          string `gorm:"column:host"`
	Port                          int    `gorm:"column:port"`
	PointCount                    int64  `gorm:"column:point_count"`
	BoundPointCount               int64  `gorm:"column:bound_point_count"`
	UnboundPointCount             int64  `gorm:"column:unbound_point_count"`
	BoundDeviceCount              int64  `gorm:"column:bound_device_count"`
	BusinessTypeBoundPointCount   int64  `gorm:"column:business_type_bound_point_count"`
	BusinessTypeUnboundPointCount int64  `gorm:"column:business_type_unbound_point_count"`
}

// GetLinkBindingStat 统计单站点下指定装置的点位/设备/业务类型绑定计数。
// stationID 必填，linkKey / linkID 至少传一个用于收敛到单装置。
func (s *DevicePointMappingStore) GetLinkBindingStat(ctx context.Context, stationID, linkKey, linkID string) (LinkBindingStat, error) {
	applyScope := func(db *gorm.DB) *gorm.DB {
		db = db.Where("station = ?", stationID)
		if linkKey != "" {
			db = db.Where("link_key = ?", linkKey)
		}
		if linkID != "" {
			db = db.Where("link_id = ?", linkID)
		}
		return db
	}

	var stat LinkBindingStat
	if err := applyScope(s.db.WithContext(ctx).Model(&IecDevicePointMapping{})).
		Select(
			"COUNT(*) AS point_count, "+
				"COALESCE(SUM(CASE WHEN device_id <> ? THEN 1 ELSE 0 END), 0) AS bound_point_count, "+
				"COALESCE(SUM(CASE WHEN device_id = ? THEN 1 ELSE 0 END), 0) AS unbound_point_count, "+
				"COUNT(DISTINCT CASE WHEN device_id <> ? THEN device_id END) AS bound_device_count, "+
				"COALESCE(SUM(CASE WHEN business_type <> ? THEN 1 ELSE 0 END), 0) AS business_type_bound_point_count, "+
				"COALESCE(SUM(CASE WHEN business_type = ? THEN 1 ELSE 0 END), 0) AS business_type_unbound_point_count",
			util.Unassigned, util.Unassigned, util.Unassigned, util.Unassigned, util.Unassigned,
		).
		Find(&stat).Error; err != nil {
		return LinkBindingStat{}, err
	}

	var endpoint struct {
		StationId string `gorm:"column:station_id"`
		LinkKey   string `gorm:"column:link_key"`
		LinkId    string `gorm:"column:link_id"`
		Host      string `gorm:"column:host"`
		Port      int    `gorm:"column:port"`
	}
	if err := applyScope(s.db.WithContext(ctx).Model(&IecDevicePointMapping{})).
		Select("station AS station_id, link_key, link_id, host, port").
		Order("update_time DESC").Order("id DESC").Limit(1).
		Find(&endpoint).Error; err != nil {
		return LinkBindingStat{}, err
	}
	if endpoint.LinkKey != "" || endpoint.LinkId != "" {
		stat.StationId = endpoint.StationId
		stat.LinkKey = endpoint.LinkKey
		stat.LinkId = endpoint.LinkId
		stat.Host = endpoint.Host
		stat.Port = endpoint.Port
	}
	return stat, nil
}

// LinkEndpoint 装置（链路）当前展示用的从站地址。
//
// 取该链路最近一次更新的映射记录；IP/端口随映射刷新，链路身份仍以 link_key / link_id 为准。
type LinkEndpoint struct {
	StationId string    `gorm:"column:station_id" json:"station_id"`
	LinkKey   string    `gorm:"column:link_key" json:"link_key"`
	Host      string    `gorm:"column:host" json:"host"`
	Port      int       `gorm:"column:port" json:"port"`
	UpdatedAt time.Time `gorm:"column:last_update" json:"last_update"`
}

// ListLinkEndpoints 返回每条链路最近一次更新记录中的 host/port，用于装置目录展示。
//
// 两步查询：先取链路清单（行数等于链路数），再逐条链路按 update_time 倒序取一条。
// 相比窗口函数一次排序整张映射表，这里每次只扫单条链路的点位行，开销随链路数增长而非点位数。
// id 为 UUIDv7，update_time 同值时按 id 倒序等价于按写入时间兜底。
func (s *DevicePointMappingStore) ListLinkEndpoints(ctx context.Context, stationID, linkKey string) ([]LinkEndpoint, error) {
	db := s.db.WithContext(ctx).Model(&IecDevicePointMapping{})
	if stationID != "" {
		db = db.Where("station = ?", stationID)
	}
	if linkKey != "" {
		db = db.Where("link_key = ?", linkKey)
	}

	var links []LinkEndpoint
	if err := db.Select("station AS station_id, link_key").
		Group("station").Group("link_key").Order("station").Order("link_key").
		Find(&links).Error; err != nil {
		return nil, err
	}

	endpoints := make([]LinkEndpoint, 0, len(links))
	for _, link := range links {
		var endpoint LinkEndpoint
		if err := s.db.WithContext(ctx).Model(&IecDevicePointMapping{}).
			Select("station AS station_id, link_key, host, port, update_time AS last_update").
			Where("station = ?", link.StationId).
			Where("link_key = ?", link.LinkKey).
			Order("update_time DESC").Order("id DESC").Limit(1).
			Find(&endpoint).Error; err != nil {
			return nil, err
		}
		if endpoint.LinkKey == "" {
			continue // 取链路清单后数据被并发删除，跳过
		}
		endpoints = append(endpoints, endpoint)
	}
	return endpoints, nil
}

// CreatePm 首次 ASDU 到达时创建点位映射。
//
// 调用方已确认该地址的映射不存在，这里直接入库并写入缓存。
// 创建失败直接返回错误，本轮 ASDU 跳过，下次 ASDU 到达时重试。
func (s *DevicePointMappingStore) CreatePm(ctx context.Context, seed PointMappingSeed) (*IecDevicePointMapping, error) {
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

	mapping := &IecDevicePointMapping{
		Station:      seed.Station,
		LinkKey:      linkKey,
		LinkId:       linkID,
		Host:         host,
		Port:         seed.Port,
		PointId:      pointID,
		Coa:          seed.Coa,
		Ioa:          seed.Ioa,
		DeviceId:     util.Unassigned,
		BusinessType: util.Unassigned,
		PointType:    seed.PointType,
		EnablePush:   1,
	}
	if err := s.db.WithContext(ctx).Create(mapping).Error; err != nil {
		return nil, err
	}
	s.cacheSet(mapping)
	return mapping, nil
}

// FillPointTypeIfUnset 幂等回填点位类型：仅当库中 point_type=0 时更新为 pointType。
// 返回是否实际更新；更新成功后同步刷新缓存中的点位类型。
func (s *DevicePointMappingStore) FillPointTypeIfUnset(ctx context.Context, pointID string, pointType int) (bool, error) {
	pointID = strings.TrimSpace(pointID)
	if pointID == "" || pointType == 0 {
		return false, nil
	}
	result := s.db.WithContext(ctx).Model(&IecDevicePointMapping{}).
		Where("point_id = ? AND point_type = 0", pointID).
		Update("point_type", pointType)
	if result.Error != nil {
		return false, result.Error
	}
	if result.RowsAffected == 0 {
		return false, nil
	}

	key := s.GenerateCacheKey(pointID)
	if val, ok := s.cache.Get(key); ok {
		if entry, ok := val.(CacheEntry[IecDevicePointMapping]); ok && entry.Valid {
			entry.Data.PointType = pointType
			s.cache.Set(key, entry)
		}
	}
	return true, nil
}

// UpdateHostPortByPointID 用当前 ASDU 的实际链路地址同步点位映射的 host/port。
// 装置变更 IP 后，历史映射记录了旧地址，会导致映射查询与控制指令仍路由到旧地址；
// 推送链路以设备真实地址为准，更新后由调用方清理点位映射缓存。
func (s *DevicePointMappingStore) UpdateHostPortByPointID(ctx context.Context, pointID string, host string, port int) (bool, error) {
	pointID = strings.TrimSpace(pointID)
	host = strings.TrimSpace(host)
	if pointID == "" || host == "" || port < 1 || port > 65535 {
		return false, nil
	}
	result := s.db.WithContext(ctx).Model(&IecDevicePointMapping{}).
		Where("point_id = ?", pointID).
		Updates(map[string]any{"host": host, "port": port})
	if result.Error != nil {
		return false, result.Error
	}
	return result.RowsAffected > 0, nil
}

// DeviceCacheKey 设备缓存清理的业务键（场站 + 设备ID）。
type DeviceCacheKey struct {
	Station  string
	DeviceID string
}

// RemoveCacheByDevice 清除某设备下所有点位的映射缓存，返回实际清除的缓存条数。
// 设备新增/改名/删除后调用，保证推送链路立即读取到最新设备信息。
func (s *DevicePointMappingStore) RemoveCacheByDevice(ctx context.Context, station, deviceID string) (int64, error) {
	return s.RemoveCacheByDevices(ctx, []DeviceCacheKey{{Station: station, DeviceID: deviceID}})
}

// RemoveCacheByDevices 批量清除多个设备下所有点位的映射缓存，返回实际清除的缓存条数。
// 按设备业务键组合查询映射，避免大批量导入时逐设备查库。
func (s *DevicePointMappingStore) RemoveCacheByDevices(ctx context.Context, devices []DeviceCacheKey) (int64, error) {
	if len(devices) == 0 {
		return 0, nil
	}
	unique := make([]DeviceCacheKey, 0, len(devices))
	seen := make(map[DeviceCacheKey]struct{}, len(devices))
	for _, device := range devices {
		key := DeviceCacheKey{
			Station:  strings.TrimSpace(device.Station),
			DeviceID: strings.TrimSpace(device.DeviceID),
		}
		if key.Station == "" || key.DeviceID == "" {
			continue
		}
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		unique = append(unique, key)
	}
	if len(unique) == 0 {
		return 0, nil
	}

	grouped := make(map[string][]string, len(unique))
	for _, key := range unique {
		grouped[key.Station] = append(grouped[key.Station], key.DeviceID)
	}
	pointIDs := make([]string, 0, len(unique))
	for station, deviceIDs := range grouped {
		for start := 0; start < len(deviceIDs); start += importQueryChunk {
			end := min(start+importQueryChunk, len(deviceIDs))
			var found []string
			if err := s.db.WithContext(ctx).Model(&IecDevicePointMapping{}).
				Where("station = ? AND device_id IN ?", station, deviceIDs[start:end]).
				Pluck("point_id", &found).Error; err != nil {
				return 0, err
			}
			pointIDs = append(pointIDs, found...)
		}
	}

	var clearedCount int64
	for _, pointID := range pointIDs {
		pointID = strings.TrimSpace(pointID)
		if pointID == "" {
			continue
		}
		key := s.GenerateCacheKey(pointID)
		if _, exists := s.cache.Get(key); !exists {
			continue
		}
		s.cache.Del(key)
		clearedCount++
	}
	return clearedCount, nil
}

// RemoveCache 按 point_id 清除点位映射缓存；入参可传裸 point_id 或已带前缀的缓存 key。
func (s *DevicePointMappingStore) RemoveCache(ctx context.Context, keys ...string) error {
	for _, key := range keys {
		if normalized := s.GenerateCacheKey(key); normalized != "" {
			s.cache.Del(normalized)
		}
	}
	return nil
}

// GetCache 按 point_id 查询点位映射缓存；入参可传裸 point_id 或已带前缀的缓存 key。
func (s *DevicePointMappingStore) GetCache(ctx context.Context, key string) (any, bool) {
	normalized := s.GenerateCacheKey(key)
	if normalized == "" {
		return nil, false
	}
	return s.cache.Get(normalized)
}

// GenerateCacheKey 生成点位映射缓存 key，对已带前缀的入参保持幂等。
func (s *DevicePointMappingStore) GenerateCacheKey(pointID string) string {
	pointID = strings.TrimSpace(pointID)
	if pointID == "" || strings.HasPrefix(pointID, pointMappingCacheKeyPrefix) {
		return pointID
	}
	return pointMappingCacheKeyPrefix + pointID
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
	val, err := s.cache.Take(key, func() (any, error) {
		queryCtx := gormx.WithoutSQLTrace(gormx.WithoutRecordNotFound(ctx))
		mapping, err := s.FindOneByPointID(queryCtx, pointID)
		if err != nil {
			// 未找到或查询出错均返回 error，Take 不写缓存。
			return nil, err
		}
		return CacheEntry[IecDevicePointMapping]{
			Data:  *mapping,
			Valid: true,
		}, nil
	})
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, false, nil
		}
		return nil, false, err
	}
	entry, ok := val.(CacheEntry[IecDevicePointMapping])
	if !ok || !entry.Valid {
		return nil, false, nil
	}
	data := entry.Data
	return &data, true, nil
}

func (s *DevicePointMappingStore) cacheSet(mapping *IecDevicePointMapping) {
	if mapping == nil || mapping.PointId == "" {
		return
	}
	s.cache.Set(s.GenerateCacheKey(mapping.PointId), CacheEntry[IecDevicePointMapping]{
		Data:  *mapping,
		Valid: true,
	})
}

func (m *IecDevicePointMapping) ToPointMapping() *types.PointMapping {
	if m == nil {
		return nil
	}
	// 保证下游 pm.deviceId / pm.businessType 始终有值，空值统一按 __unassigned__ 输出。
	mapping := *m
	mapping.applyAssignmentDefaults()
	deviceName := ""
	if mapping.Device != nil {
		deviceName = mapping.Device.DeviceName
	}
	return &types.PointMapping{
		DeviceId:     mapping.DeviceId,
		DeviceName:   deviceName,
		PointName:    mapping.PointName.String,
		BusinessType: mapping.BusinessType,
		Ext1:         mapping.Ext1.String,
		Ext2:         mapping.Ext2.String,
		Ext3:         mapping.Ext3.String,
		Ext4:         mapping.Ext4.String,
		Ext5:         mapping.Ext5.String,
	}
}

// Create 创建点位映射；(link_id, coa, ioa) 冲突由唯一索引兜底。
func (s *DevicePointMappingStore) Create(ctx context.Context, mapping *IecDevicePointMapping) (*IecDevicePointMapping, error) {
	if mapping == nil {
		return nil, fmt.Errorf("iec_device_point_mapping: mapping 不能为空")
	}
	// BeforeCreate hook 会自动推导 link_id 和 point_id，补齐 device_id/business_type 默认值并校验必填字段
	// enable_push 由调用方设置，不在此处设置默认值
	if err := s.db.WithContext(ctx).Create(mapping).Error; err != nil {
		return nil, err
	}
	// 创建后清除缓存，确保查询能拿到最新数据
	if mapping.PointId != "" {
		s.RemoveCache(ctx, mapping.PointId)
	}
	return mapping, nil
}

// Update 更新点位映射；只允许更新 host/port/device_id/business_type/point_name/enable_push/description/ext*。
// station/link_key/link_id/coa/ioa 是业务唯一键，不允许修改。
func (s *DevicePointMappingStore) Update(ctx context.Context, id string, updates map[string]any) (*IecDevicePointMapping, error) {
	var mapping IecDevicePointMapping
	err := s.db.WithContext(ctx).Preload("Device").Where("id = ?", id).First(&mapping).Error
	if err != nil {
		return nil, err
	}

	// 只允许更新指定字段
	allowedFields := map[string]bool{
		"host": true, "port": true,
		"device_id": true, "business_type": true, "point_name": true, "enable_push": true, "description": true,
		"ext_1": true, "ext_2": true, "ext_3": true, "ext_4": true, "ext_5": true, "update_user": true,
	}
	filtered := make(map[string]any)
	for k, v := range updates {
		if allowedFields[k] {
			filtered[k] = v
		}
	}
	if rawHost, ok := filtered["host"]; ok {
		host, ok := rawHost.(string)
		if !ok {
			return nil, fmt.Errorf("iec_device_point_mapping: host 必须为字符串")
		}
		host = strings.TrimSpace(host)
		if err := validateMappingHost(host); err != nil {
			return nil, err
		}
		filtered["host"] = host
	}
	if rawPort, ok := filtered["port"]; ok {
		port, ok := rawPort.(int)
		if !ok {
			return nil, fmt.Errorf("iec_device_point_mapping: port 必须为整数")
		}
		if err := validateMappingPort(port); err != nil {
			return nil, err
		}
		filtered["port"] = port
	}
	if rawPointName, ok := filtered["point_name"]; ok {
		pointName, ok := rawPointName.(string)
		if !ok {
			return nil, fmt.Errorf("iec_device_point_mapping: point_name 必须为字符串")
		}
		filtered["point_name"] = NullableString(pointName)
	}
	if rawDeviceID, ok := filtered["device_id"]; ok {
		deviceID, ok := rawDeviceID.(string)
		if !ok {
			return nil, fmt.Errorf("iec_device_point_mapping: device_id 必须为字符串")
		}
		deviceID = strings.TrimSpace(deviceID)
		if err := util.ValidateTopicSegment("device_id", deviceID, util.DeviceIDMaxBytes); err != nil {
			return nil, fmt.Errorf("iec_device_point_mapping: %w", err)
		}
		filtered["device_id"] = deviceID
	}

	if len(filtered) == 0 {
		return &mapping, nil // 无可更新字段
	}

	// Model 不传入已 Preload Device 的 mapping，避免 GORM 联动改写关联设备表；
	// 仅按主键更新映射表自身字段，并保留 update_time 自动刷新。
	if err := s.db.WithContext(ctx).
		Model(&IecDevicePointMapping{}).
		Where("id = ?", id).
		Updates(filtered).Error; err != nil {
		return nil, err
	}

	// 更新后清除缓存
	if mapping.PointId != "" {
		s.RemoveCache(ctx, mapping.PointId)
	}

	// 重新查询返回最新数据
	var updated IecDevicePointMapping
	if err := s.db.WithContext(ctx).Preload("Device").Where("id = ?", id).First(&updated).Error; err != nil {
		return nil, err
	}
	return &updated, nil
}

// Delete 物理删除点位映射（关系库真删除，不触碰时序库子表结构与历史数据）。
// 真删除会释放 (link_id, coa, ioa) 与 point_id 唯一键，点位重新上报时可再次自动初始化映射。
func (s *DevicePointMappingStore) Delete(ctx context.Context, id string) (*IecDevicePointMapping, error) {
	var mapping IecDevicePointMapping
	if err := s.db.WithContext(ctx).Where("id = ?", id).First(&mapping).Error; err != nil {
		return nil, err
	}
	if err := s.db.WithContext(ctx).Unscoped().Delete(&mapping).Error; err != nil {
		return nil, err
	}
	if mapping.PointId != "" {
		_ = s.RemoveCache(ctx, mapping.PointId)
	}
	return &mapping, nil
}

type importingPointKey struct {
	linkID string
	coa    int
	ioa    int
}

func pointImportKey(row PointImportRow) importingPointKey {
	return importingPointKey{linkID: row.LinkID, coa: row.Coa, ioa: row.Ioa}
}

// ImportPointMappings 批量刷新点位映射（切片入口）。
func (s *DevicePointMappingStore) ImportPointMappings(ctx context.Context, rows []PointImportRow, operator string, progress func(ImportProgress)) (created, updated int64, err error) {
	stats, err := s.ImportPointMappingsStream(ctx, operator, sliceImportSource(rows), ImportCallbacks{OnProgress: progress})
	return stats.Created, stats.Updated, err
}

// ImportPointMappingsStream 流式批量刷新点位映射：边解析边按 500 行分批校验设备并 upsert。
// 单行格式错误或跨行校验失败的行会被跳过并计入 Ignored；每批独立事务提交，
// 数据库写入失败只回滚当前批并保留已提交批次数与统计。
func (s *DevicePointMappingStore) ImportPointMappingsStream(ctx context.Context, operator string, source func(emit func(PointImportRow) error, reject func(ImportIssue) error) error, callbacks ImportCallbacks) (ImportProgress, error) {
	operator = strings.TrimSpace(operator)
	return importStream(ctx, s.db, source, importStreamOptions[PointImportRow, importingPointKey]{
		keyOf:  pointImportKey,
		filter: filterValidPointRows,
		prepare: func(tx *gorm.DB, rows []PointImportRow) (map[importingPointKey]struct{}, error) {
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
		if err := tx.Model(&IecDevicePointMapping{}).Create(&newMappings).Error; err != nil {
			return nil, err
		}
	}
	if err := updateExistingPointMappings(tx, updates, operator, now); err != nil {
		return nil, err
	}
	return existingKeys, nil
}

func effectivePointAssignment(row PointImportRow, current IecDevicePointMapping, exists bool) (pointType, enablePush int) {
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

// newPointMappingRecord 使用 map 批量写入，避免 GORM 把 enable_push=0 当作零值替换成默认值 1。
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
		"host":          row.Host,
		"port":          row.Port,
		"point_id":      pointID,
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
func filterValidPointRows(tx *gorm.DB, rows []PointImportRow) ([]PointImportRow, []ImportIssue, error) {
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
		if err := tx.Model(&IecBusinessType{}).
			Where("code IN ? AND enabled = ?", codes[start:end], 1).
			Pluck("code", &existingCodes).Error; err != nil {
			return nil, nil, err
		}
		for _, code := range existingCodes {
			enabled[code] = struct{}{}
		}
	}

	validRows := make([]PointImportRow, 0, len(rows))
	issues := make([]ImportIssue, 0)
	for _, row := range rows {
		if assignedImportValue(row.DeviceID) {
			if _, ok := foundDevices[importingDeviceKey{station: row.Station, deviceID: row.DeviceID}]; !ok {
				issues = append(issues, ImportIssue{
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
				issues = append(issues, ImportIssue{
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

// loadExistingPointMappingsForImport 按 (link_id, coa) 分组后使用唯一索引精确预查已有映射。
func loadExistingPointMappingsForImport(tx *gorm.DB, rows []PointImportRow) (map[importingPointKey]IecDevicePointMapping, error) {
	type queryGroupKey struct {
		linkID string
		coa    int
	}
	grouped := make(map[queryGroupKey][]int, len(rows))
	for _, row := range rows {
		key := queryGroupKey{linkID: row.LinkID, coa: row.Coa}
		grouped[key] = append(grouped[key], row.Ioa)
	}
	out := make(map[importingPointKey]IecDevicePointMapping, len(rows))
	for group, ioas := range grouped {
		for start := 0; start < len(ioas); start += importQueryChunk {
			end := min(start+importQueryChunk, len(ioas))
			var found []IecDevicePointMapping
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
	{name: "host", value: func(update pointImportUpdate) any { return update.Row.Host }},
	{name: "port", value: func(update pointImportUpdate) any { return update.Row.Port }},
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
	return batchUpdateByID(tx, &IecDevicePointMapping{}, updates,
		func(update pointImportUpdate) string { return update.ID },
		pointImportUpdateColumns, operator, now)
}

// pointMappingExportQuery 构造点表台账导出查询，筛选口径与 ListPoints 保持一致。
func (s *DevicePointMappingStore) pointMappingExportQuery(ctx context.Context, filter ExportFilter) *gorm.DB {
	db := s.db.WithContext(ctx).Model(&IecDevicePointMapping{})
	if station := strings.TrimSpace(filter.Station); station != "" {
		db = db.Where("station = ?", station)
	}
	if len(filter.LinkIDs) > 0 {
		db = db.Where("link_id IN ?", filter.LinkIDs)
	}
	if len(filter.DeviceIDs) > 0 {
		db = db.Where("device_id IN ?", filter.DeviceIDs)
	} else if deviceID := strings.TrimSpace(filter.DeviceID); deviceID != "" {
		db = db.Where("device_id = ?", deviceID)
	}
	if businessType := strings.TrimSpace(filter.BusinessType); businessType != "" {
		db = db.Where("business_type = ?", businessType)
	}
	if len(filter.PointTypes) > 0 {
		db = db.Where("point_type IN ?", filter.PointTypes)
	}
	if deptCode := strings.TrimSpace(filter.DeptCode); deptCode != "" {
		db = db.Where("dept_code = ?", deptCode)
	}
	if len(filter.PointIDs) > 0 {
		db = db.Where("point_id IN ?", filter.PointIDs)
	} else if keyword := strings.TrimSpace(filter.Keyword); keyword != "" {
		like := "%" + keyword + "%"
		// 设备名称模糊匹配使用 GORM 模型子查询，自动补齐设备表软删除过滤条件。
		deviceSub := s.db.WithContext(ctx).Model(&IecDevice{}).
			Select("1").
			Where("iec_device.station = iec_device_point_mapping.station").
			Where("iec_device.device_id = iec_device_point_mapping.device_id").
			Where("iec_device.device_name LIKE ?", like)
		db = db.Where("point_id LIKE ? OR point_name LIKE ? OR device_id LIKE ? OR EXISTS (?)", like, like, like, deviceSub)
	}
	return db
}

// CountExport 按筛选条件统计当前未软删除的点位映射总数（台账导出用）。
func (s *DevicePointMappingStore) CountExport(ctx context.Context, filter ExportFilter) (int64, error) {
	var count int64
	err := s.pointMappingExportQuery(ctx, filter).Count(&count).Error
	return count, err
}

// StreamExport 基于主键 id 游标分批读取点位映射台账，筛选与软删除条件均由 GORM 模型生成。
func (s *DevicePointMappingStore) StreamExport(ctx context.Context, filter ExportFilter, batchSize int, fn func([]IecDevicePointMapping) error) error {
	if batchSize <= 0 {
		batchSize = 1000
	}
	lastID := ""
	for {
		var rows []IecDevicePointMapping
		query := s.pointMappingExportQuery(ctx, filter).
			Order("id ASC").
			Limit(batchSize)
		if lastID != "" {
			query = query.Where("id > ?", lastID)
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
		lastID = rows[len(rows)-1].Id
	}
}

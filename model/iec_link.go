package model

import (
	"context"
	"fmt"
	"strings"

	"zero-service/common/gormx"
	"zero-service/common/iec104/util"

	"gorm.io/gorm"
)

// IecLink 装置（链路）元数据表。
//
// 设计约束：
//   - 一个装置由 link_id 唯一标识，link_key 为用户维护的稳定业务键；
//   - host/port 属于装置级属性，从点位映射表移出，统一在本表维护；
//   - 不存储点位数量等派生统计，目录点位数实时从点位映射表聚合。
type IecLink struct {
	gormx.LegacyStringBaseModel // id / create_time / update_time / delete_time / is_deleted

	CreateUser string `gorm:"column:create_user;size:64;default:'';comment:创建人" json:"create_user"`
	UpdateUser string `gorm:"column:update_user;size:64;default:'';comment:更新人" json:"update_user"`

	Station string `gorm:"column:station;size:64;not null;index:idx_iec_link_station;comment:业务站点标识，必填" json:"station"`
	LinkKey string `gorm:"column:link_key;size:64;not null;uniqueIndex:uk_iec_link_link_key;comment:链路业务键，必填" json:"link_key"`
	LinkId  string `gorm:"column:link_id;size:64;not null;uniqueIndex:uk_iec_link_link_id;comment:链路技术标识，由 link_key 派生" json:"link_id"`
	Host    string `gorm:"column:host;size:64;not null;comment:从站 IP 或域名，必填" json:"host"`
	Port    int    `gorm:"column:port;not null;comment:从站端口，必填，范围 1-65535" json:"port"`
}

func (IecLink) TableName() string { return "iec_link" }

// BeforeSave 统一裁剪空白并校验装置元数据。
func (m *IecLink) BeforeSave(tx *gorm.DB) error {
	if m == nil {
		return nil
	}
	normalized, err := normalizeIecLinkSeed(IecLinkSeed{
		Station: m.Station,
		LinkKey: m.LinkKey,
		LinkId:  m.LinkId,
		Host:    m.Host,
		Port:    m.Port,
	})
	if err != nil {
		return fmt.Errorf("iec_link: %w", err)
	}
	m.Station = normalized.Station
	m.LinkKey = normalized.LinkKey
	m.LinkId = normalized.LinkId
	m.Host = normalized.Host
	m.Port = normalized.Port
	m.CreateUser = strings.TrimSpace(m.CreateUser)
	m.UpdateUser = strings.TrimSpace(m.UpdateUser)
	return nil
}

// IecLinkSeed 装置元数据写入种子。
type IecLinkSeed struct {
	Station string
	LinkKey string
	LinkId  string
	Host    string
	Port    int
}

func normalizeIecLinkSeed(seed IecLinkSeed) (IecLinkSeed, error) {
	seed.Station = strings.TrimSpace(seed.Station)
	seed.LinkKey = strings.TrimSpace(seed.LinkKey)
	seed.LinkId = strings.TrimSpace(seed.LinkId)
	seed.Host = strings.TrimSpace(seed.Host)

	if err := util.ValidateTopicSegment("station", seed.Station, util.StationMaxBytes); err != nil {
		return seed, err
	}
	if !util.ValidLinkKey(seed.LinkKey) {
		return seed, fmt.Errorf("link_key 不合法: %q", seed.LinkKey)
	}
	if seed.LinkId == "" {
		seed.LinkId = util.LinkIDFromKey(seed.LinkKey)
	}
	if !util.ValidLinkID(seed.LinkId) {
		return seed, fmt.Errorf("link_id 不合法: %q", seed.LinkId)
	}
	if err := validateMappingHost(seed.Host); err != nil {
		return seed, err
	}
	if err := validateMappingPort(seed.Port); err != nil {
		return seed, err
	}
	return seed, nil
}

func upsertIecLinkTx(tx *gorm.DB, seed IecLinkSeed, operator string) (*IecLink, error) {
	seed, err := normalizeIecLinkSeed(seed)
	if err != nil {
		return nil, err
	}
	operator = strings.TrimSpace(operator)
	assign := map[string]any{
		"station":  seed.Station,
		"link_key": seed.LinkKey,
		"link_id":  seed.LinkId,
		"host":     seed.Host,
		"port":     seed.Port,
	}
	if operator != "" {
		assign["create_user"] = operator
		assign["update_user"] = operator
	}
	var link IecLink
	if err := tx.Where("link_id = ?", seed.LinkId).Assign(assign).FirstOrCreate(&link).Error; err != nil {
		return nil, err
	}
	link.Station = seed.Station
	link.LinkKey = seed.LinkKey
	link.LinkId = seed.LinkId
	link.Host = seed.Host
	link.Port = seed.Port
	if operator != "" {
		link.UpdateUser = operator
	}
	return &link, nil
}

// loadIecLinksForImport 批量预查已存在的装置表记录，用于导入前装置存在性与归属校验。
func loadIecLinksForImport(tx *gorm.DB, rows []PointImportRow) (map[string]IecLink, error) {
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
	out := make(map[string]IecLink, len(ids))
	for start := 0; start < len(ids); start += importQueryChunk {
		end := min(start+importQueryChunk, len(ids))
		var links []IecLink
		if err := tx.Where("link_id IN ?", ids[start:end]).Find(&links).Error; err != nil {
			return nil, err
		}
		for i := range links {
			out[links[i].LinkId] = links[i]
		}
	}
	return out, nil
}

// IecLinkStore 装置元数据存储。
type IecLinkStore struct {
	db *gormx.DB
}

func NewIecLinkStore(db *gormx.DB) *IecLinkStore {
	return &IecLinkStore{db: db}
}

// UpsertFromClient 同步 caller 配置中的装置元数据；存在时更新 station/link_key/host/port。
func (s *IecLinkStore) UpsertFromClient(ctx context.Context, seed IecLinkSeed) (*IecLink, error) {
	return upsertIecLinkTx(s.db.WithContext(ctx).DB, seed, "")
}

func (s *IecLinkStore) FindByLinkID(ctx context.Context, linkID string) (*IecLink, error) {
	var link IecLink
	if err := s.db.WithContext(ctx).Where("link_id = ?", strings.TrimSpace(linkID)).First(&link).Error; err != nil {
		return nil, err
	}
	return &link, nil
}

// FindByScope 按站点 / link_key / link_id 定位单个装置。
func (s *IecLinkStore) FindByScope(ctx context.Context, stationID, linkKey, linkID string) (*IecLink, error) {
	db := s.db.WithContext(ctx).Model(&IecLink{})
	if stationID = strings.TrimSpace(stationID); stationID != "" {
		db = db.Where("station = ?", stationID)
	}
	if linkKey = strings.TrimSpace(linkKey); linkKey != "" {
		db = db.Where("link_key = ?", linkKey)
	}
	if linkID = strings.TrimSpace(linkID); linkID != "" {
		db = db.Where("link_id = ?", linkID)
	}
	var link IecLink
	if err := db.First(&link).Error; err != nil {
		return nil, err
	}
	return &link, nil
}

// CountTotals 统计装置表总装置数与去重场站数。
func (s *IecLinkStore) CountTotals(ctx context.Context) (stations, links int64, err error) {
	type totals struct {
		Stations int64 `gorm:"column:stations"`
		Links    int64 `gorm:"column:links"`
	}
	var row totals
	if err := s.db.WithContext(ctx).Model(&IecLink{}).
		Select("COUNT(DISTINCT station) AS stations, COUNT(*) AS links").
		Scan(&row).Error; err != nil {
		return 0, 0, err
	}
	return row.Stations, row.Links, nil
}

// CountByStations 按站点统计装置表记录数，返回 station → 装置数。
func (s *IecLinkStore) CountByStations(ctx context.Context, stationIDs []string) (map[string]int64, error) {
	out := make(map[string]int64, len(stationIDs))
	if len(stationIDs) == 0 {
		return out, nil
	}
	type countRow struct {
		Station string `gorm:"column:station"`
		Cnt     int64  `gorm:"column:cnt"`
	}
	var rows []countRow
	if err := s.db.WithContext(ctx).Model(&IecLink{}).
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

// CountByStation 统计指定站点在装置表中的装置数量。
func (s *IecLinkStore) CountByStation(ctx context.Context, stationID string) (int64, error) {
	var count int64
	if err := s.db.WithContext(ctx).Model(&IecLink{}).
		Where("station = ?", strings.TrimSpace(stationID)).
		Count(&count).Error; err != nil {
		return 0, err
	}
	return count, nil
}

// ListStationStats 按站点聚合装置数量，支持真分页；点位数由点表实时聚合补齐。
func (s *IecLinkStore) ListStationStats(ctx context.Context, stationID string, page, pageSize int64) ([]StationStat, int64, error) {
	base := s.db.WithContext(ctx).Model(&IecLink{})
	if stationID != "" {
		base = base.Where("station = ?", stationID)
	}
	var stats []StationStat
	result, err := gormx.QueryPage[StationStat](
		base.Select("station AS station_id, COUNT(*) AS link_count").Group("station").Order("station"),
		page, pageSize, &stats,
	)
	if err != nil {
		return nil, 0, err
	}
	return stats, result.Total, nil
}

// List 查询装置目录元数据，支持 station / linkKey 过滤与真分页。
func (s *IecLinkStore) List(ctx context.Context, stationID, linkKey string, page, pageSize int64) ([]IecLink, int64, error) {
	base := s.db.WithContext(ctx).Model(&IecLink{})
	if stationID = strings.TrimSpace(stationID); stationID != "" {
		base = base.Where("station = ?", stationID)
	}
	if linkKey = strings.TrimSpace(linkKey); linkKey != "" {
		base = base.Where("link_key = ?", linkKey)
	}
	var links []IecLink
	result, err := gormx.QueryPage[IecLink](
		base.Order("station").Order("link_key").Order("link_id"),
		page, pageSize, &links,
	)
	if err != nil {
		return nil, 0, err
	}
	return links, result.Total, nil
}

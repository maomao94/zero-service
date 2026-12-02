package gormmodel

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"zero-service/common/gormx"
	"zero-service/common/iec104/types"
	"zero-service/model"

	"github.com/zeromicro/go-zero/core/collection"
	"gorm.io/gorm"
)

const devicePointMappingCacheExpiration = 24 * time.Hour

// GormDevicePointMapping maps the device_point_mapping table used by ieccaller.
type GormDevicePointMapping struct {
	gormx.LegacyStringBaseModel // id / create_time / update_time / delete_time / is_deleted

	CreateUser string `gorm:"column:create_user;size:64;default:'';comment:创建人" json:"create_user"`
	UpdateUser string `gorm:"column:update_user;size:64;default:'';comment:更新人" json:"update_user"`
	DeptCode   string `gorm:"column:dept_code;size:64;default:'';comment:机构code" json:"dept_code"`

	Station     string         `gorm:"column:station;size:64;not null;default:'';index:idx_device_point_mapping_station;comment:业务站点标识，仅用于筛选" json:"station"`
	LinkId      string         `gorm:"column:link_id;size:64;not null;default:'';index:idx_device_point_mapping_link_id;comment:链路标识，动环设备维度" json:"link_id"`
	Host        string         `gorm:"column:host;size:64;not null;default:'';index:idx_device_point_mapping_link,priority:1;comment:从站 IP 或域名" json:"host"`
	Port        int            `gorm:"column:port;not null;default:0;index:idx_device_point_mapping_link,priority:2;comment:从站端口" json:"port"`
	PointId     sql.NullString `gorm:"column:point_id;size:80;uniqueIndex:uk_device_point_mapping_point_id;comment:点位全局唯一标识" json:"point_id"`
	Coa         int            `gorm:"column:coa;not null;default:0;index:idx_device_point_mapping_link,priority:3;comment:与 TDengine coa 对应" json:"coa"`
	Ioa         int            `gorm:"column:ioa;not null;default:0;index:idx_device_point_mapping_link,priority:4;comment:与 TDengine ioa 对应" json:"ioa"`
	DeviceId    string         `gorm:"column:device_id;size:64;not null;default:'';comment:设备编号/ID" json:"device_id"`
	DeviceName  string         `gorm:"column:device_name;size:128;not null;default:'';comment:设备名称" json:"device_name"`
	EnablePush  int            `gorm:"column:enable_push;not null;default:1;comment:是否允许caller服务推送数据：0-不允许，1-允许" json:"enable_push"`
	Description sql.NullString `gorm:"column:description;size:256;default:'';comment:备注信息" json:"description"`
	Ext1        sql.NullString `gorm:"column:ext_1;size:64;default:'';comment:扩展字段1，如：alarm, normal, control等，用于主题拆分" json:"ext_1"`
	Ext2        sql.NullString `gorm:"column:ext_2;size:64;default:'';comment:扩展字段2" json:"ext_2"`
	Ext3        sql.NullString `gorm:"column:ext_3;size:64;default:'';comment:扩展字段3" json:"ext_3"`
	Ext4        sql.NullString `gorm:"column:ext_4;size:64;default:'';comment:扩展字段4" json:"ext_4"`
	Ext5        sql.NullString `gorm:"column:ext_5;size:64;default:'';comment:扩展字段5" json:"ext_5"`
}

func (GormDevicePointMapping) TableName() string { return "device_point_mapping" }

type DevicePointMappingFilter struct {
	Station  string
	LinkId   string
	Host     string
	Port     int64
	PointId  string
	Coa      int64
	DeviceId string
}

type DevicePointMappingStore struct {
	db    *gormx.DB
	cache *collection.Cache
}

func NewDevicePointMappingStore(db *gormx.DB) *DevicePointMappingStore {
	pmc, _ := collection.NewCache(devicePointMappingCacheExpiration, collection.WithName("pm-cache"))
	return &DevicePointMappingStore{db: db, cache: pmc}
}

func (s *DevicePointMappingStore) FindOne(ctx context.Context, id int64) (*GormDevicePointMapping, error) {
	var mapping GormDevicePointMapping
	err := s.db.WithContext(ctx).Where("id = ?", id).First(&mapping).Error
	if err != nil {
		return nil, err
	}
	return &mapping, nil
}

func (s *DevicePointMappingStore) FindOneByPointID(ctx context.Context, pointID string) (*GormDevicePointMapping, error) {
	var mapping GormDevicePointMapping
	err := s.db.WithContext(ctx).
		Where("point_id = ?", pointID).
		First(&mapping).Error
	if err != nil {
		return nil, err
	}
	return &mapping, nil
}

func (s *DevicePointMappingStore) FindPage(ctx context.Context, filter DevicePointMappingFilter, page, pageSize int64) ([]GormDevicePointMapping, int64, error) {
	db := s.db.WithContext(ctx).Model(&GormDevicePointMapping{})
	if filter.Station != "" {
		db = db.Where("station = ?", filter.Station)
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

	var mappings []GormDevicePointMapping
	result, err := gormx.QueryPage(db.Order("id DESC"), page, pageSize, &mappings)
	if err != nil {
		return nil, 0, err
	}
	return mappings, result.Total, nil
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

func (s *DevicePointMappingStore) FindCacheOneByPointID(ctx context.Context, pointID string) (*GormDevicePointMapping, bool, error) {
	key := s.GenerateCacheKey(pointID)
	// 点位映射属于可选配置：未配置点位时查不到属于常态，首次冷缓存会按点位各查一次。
	// 命中走成功查询的 trace 日志、未命中走 record not found 的错误日志，两段都关闭，避免首次刷屏；
	// 真实 SQL 错误与慢 SQL 仍会输出，调用方也继续按 Error 记录。
	ctx = gormx.WithoutSQLTrace(gormx.WithoutRecordNotFound(ctx))
	val, err := s.cache.Take(key, func() (any, error) {
		v, err := s.FindOneByPointID(ctx, pointID)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return model.CacheEntry[GormDevicePointMapping]{}, nil
			}
			return nil, err
		}
		if v == nil {
			return model.CacheEntry[GormDevicePointMapping]{}, nil
		}
		return model.CacheEntry[GormDevicePointMapping]{Data: *v, Valid: true}, nil
	})
	if err != nil {
		return nil, false, err
	}
	entry, ok := val.(model.CacheEntry[GormDevicePointMapping])
	if !ok {
		return nil, false, errors.New("cache entry type assertion failed")
	}
	if !entry.Valid {
		return nil, false, nil
	}
	cacheData := entry.Data
	return &cacheData, true, nil
}

func (m *GormDevicePointMapping) ToPointMapping() *types.PointMapping {
	if m == nil {
		return nil
	}
	return &types.PointMapping{
		DeviceId:   m.DeviceId,
		DeviceName: m.DeviceName,
		Ext1:       m.Ext1.String,
		Ext2:       m.Ext2.String,
		Ext3:       m.Ext3.String,
		Ext4:       m.Ext4.String,
		Ext5:       m.Ext5.String,
	}
}

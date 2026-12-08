package model

import (
	"context"
	"errors"

	"zero-service/common/gormx"

	"github.com/zeromicro/go-zero/core/logx"
)

// IecBusinessType 业务类型字典，供前端下拉和点位映射引用。
//
// code 是稳定编码，直接落到 TDengine 的 tag_business_type；name 仅用于展示；
// 停用通过 enabled=0 表达，排序使用 sort 升序。
type IecBusinessType struct {
	gormx.LegacyStringBaseModel

	Code    string `gorm:"column:code;size:64;not null;default:'';uniqueIndex:uk_iec_business_type_code;comment:稳定编码，落 tag_business_type" json:"code"`
	Name    string `gorm:"column:name;size:64;not null;default:'';comment:展示名称" json:"name"`
	Sort    int    `gorm:"column:sort;not null;default:0;comment:排序值，越小越靠前" json:"sort"`
	Enabled int    `gorm:"column:enabled;not null;default:1;comment:1-启用，0-停用" json:"enabled"`
}

func (IecBusinessType) TableName() string { return "iec_business_type" }

type BusinessTypeStore struct {
	db *gormx.DB
}

func NewBusinessTypeStore(db *gormx.DB) *BusinessTypeStore {
	return &BusinessTypeStore{db: db}
}

func (s *BusinessTypeStore) List(ctx context.Context, includeDisabled bool) ([]IecBusinessType, error) {
	logx.Infof("[BusinessTypeStore.List] 收到请求: includeDisabled=%v", includeDisabled)

	db := s.db.WithContext(ctx).Model(&IecBusinessType{})
	if !includeDisabled {
		db = db.Where("enabled = ?", 1)
		logx.Info("[BusinessTypeStore.List] 添加过滤条件: enabled = 1")
	} else {
		logx.Info("[BusinessTypeStore.List] 不添加过滤条件，返回全部记录（包括停用项）")
	}

	var items []IecBusinessType
	if err := db.Order("sort ASC, code ASC").Find(&items).Error; err != nil {
		logx.Errorf("[BusinessTypeStore.List] 查询失败: %v", err)
		return nil, err
	}

	logx.Infof("[BusinessTypeStore.List] 查询成功，返回 %d 条记录", len(items))
	for i := range items {
		logx.Debugf("  - [%d] code=%s, name=%s, enabled=%d", i, items[i].Code, items[i].Name, items[i].Enabled)
	}

	return items, nil
}

func (s *BusinessTypeStore) GetByCode(ctx context.Context, code string) (*IecBusinessType, error) {
	var item IecBusinessType
	if err := s.db.WithContext(ctx).Where("code = ?", code).First(&item).Error; err != nil {
		return nil, err
	}
	return &item, nil
}

func (s *BusinessTypeStore) Exists(ctx context.Context, code string) (bool, error) {
	var count int64
	err := s.db.WithContext(ctx).Model(&IecBusinessType{}).Where("code = ?", code).Count(&count).Error
	if err != nil {
		return false, err
	}
	return count > 0, nil
}

// Create 创建业务类型；code 冲突由唯一索引兜底。
// 一旦创建，不允许修改或删除，通过 enabled=0 软禁用。
func (s *BusinessTypeStore) Create(ctx context.Context, bt *IecBusinessType) (*IecBusinessType, error) {
	if bt == nil {
		return nil, errors.New("iec_business_type: business type 不能为空")
	}
	// 默认启用
	if bt.Enabled == 0 {
		bt.Enabled = 1
	}
	if err := s.db.WithContext(ctx).Create(bt).Error; err != nil {
		return nil, err
	}
	return bt, nil
}

// UpdateEnabled 更新业务类型启用状态；仅允许修改 enabled 字段。
func (s *BusinessTypeStore) UpdateEnabled(ctx context.Context, code string, enabled bool) (*IecBusinessType, error) {
	logx.Infof("[BusinessTypeStore.UpdateEnabled] code=%s, enabled=%v", code, enabled)

	enabledInt := 0
	if enabled {
		enabledInt = 1
	}

	result := s.db.WithContext(ctx).
		Model(&IecBusinessType{}).
		Where("code = ?", code).
		Update("enabled", enabledInt)

	if result.Error != nil {
		logx.Errorf("[BusinessTypeStore.UpdateEnabled] 更新失败: %v", result.Error)
		return nil, result.Error
	}
	if result.RowsAffected == 0 {
		logx.Infof("[BusinessTypeStore.UpdateEnabled] 业务类型不存在: code=%s", code)
		return nil, errors.New("业务类型不存在")
	}

	// 查询更新后的记录
	var item IecBusinessType
	if err := s.db.WithContext(ctx).Where("code = ?", code).First(&item).Error; err != nil {
		logx.Errorf("[BusinessTypeStore.UpdateEnabled] 查询更新后的记录失败: %v", err)
		return nil, err
	}

	logx.Infof("[BusinessTypeStore.UpdateEnabled] 更新成功: code=%s, enabled=%d", code, item.Enabled)
	return &item, nil
}

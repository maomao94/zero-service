package gormx

import (
	"time"

	"zero-service/common/tool"

	"gorm.io/gorm"
	"gorm.io/plugin/optimisticlock"
)

// IDModel 提供新表默认使用的 uint 主键。
type IDModel struct {
	Id uint `gorm:"primarykey" json:"id"`
}

// StringIDModel 提供适合 UUID 或外部 ID 的 string 主键。
// 未显式赋值时，BeforeCreate 会自动生成不带 "-" 的 UUID。
type StringIDModel struct {
	Id string `gorm:"primarykey;size:36" json:"id"`
}

func (m *StringIDModel) BeforeCreateID() error {
	if m.Id == "" {
		id, err := tool.SimpleUUID()
		if err != nil {
			return err
		}
		m.Id = id
	}
	return nil
}

func (m *StringIDModel) BeforeCreate(*gorm.DB) error {
	return m.BeforeCreateID()
}

// TimeMixin 提供 created_at 和 updated_at 字段。
type TimeMixin struct {
	CreatedAt time.Time `gorm:"type:timestamp;autoCreateTime:milli" json:"created_at"`
	UpdatedAt time.Time `gorm:"type:timestamp;autoUpdateTime:milli" json:"updated_at"`
}

// SoftDeleteMixin 启用 GORM 标准 deleted_at 软删除。
type SoftDeleteMixin struct {
	DeletedAt gorm.DeletedAt `gorm:"index" json:"-"`
}

// VersionMixin 提供 version 字段，用于业务侧乐观锁或版本记录。
type VersionMixin struct {
	Version optimisticlock.Version `gorm:"column:version;default:1" json:"version"`
}

// TenantMixin 提供 tenant_id 字段，用于租户隔离模型。
type TenantMixin struct {
	TenantID string `gorm:"column:tenant_id;size:64;index" json:"tenant_id"`
}

func (m *TenantMixin) BeforeCreateTenant(userCtx *UserContext) {
	if m == nil || userCtx == nil || userCtx.TenantID == "" {
		return
	}
	m.TenantID = userCtx.TenantID
}

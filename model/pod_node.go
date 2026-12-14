package model

import (
	"context"
	"strings"

	"zero-service/common/gormx"
)

// PodNode Docker 运行节点注册表。
//
// 用于替代 podengine.yaml 中静态的 DockerConfig：节点增减只改数据库，
// 服务端按需刷新客户端缓存，无需重启进程。local 节点由运行环境提供，
// 不允许在表中覆盖。
type PodNode struct {
	gormx.LegacyStringBaseModel

	Name    string `gorm:"column:name;size:64;not null;default:'';uniqueIndex:uk_pod_node_name;comment:节点名，请求 node 字段使用" json:"name"`
	Host    string `gorm:"column:host;size:255;not null;default:'';comment:Docker daemon 地址，如 tcp://10.0.0.1:2375" json:"host"`
	Remark  string `gorm:"column:remark;size:255;not null;default:'';comment:备注" json:"remark"`
	Sort    int    `gorm:"column:sort;not null;default:0;comment:排序值，越小越靠前" json:"sort"`
	Enabled int    `gorm:"column:enabled;not null;default:1;comment:1-启用，0-停用" json:"enabled"`
}

func (PodNode) TableName() string { return "pod_node" }

// Normalize 统一裁剪空白，避免同一条配置因空格产生差异。
func (m *PodNode) Normalize() {
	if m == nil {
		return
	}
	m.Name = strings.TrimSpace(m.Name)
	m.Host = strings.TrimSpace(m.Host)
	m.Remark = strings.TrimSpace(m.Remark)
}

type PodNodeStore struct {
	db *gormx.DB
}

func NewPodNodeStore(db *gormx.DB) *PodNodeStore {
	return &PodNodeStore{db: db}
}

// ListEnabled 返回启用节点，按 sort、name 升序。
func (s *PodNodeStore) ListEnabled(ctx context.Context) ([]PodNode, error) {
	var items []PodNode
	if err := s.db.WithContext(ctx).
		Where("enabled = ?", 1).
		Order("sort ASC, name ASC").
		Find(&items).Error; err != nil {
		return nil, err
	}
	return items, nil
}

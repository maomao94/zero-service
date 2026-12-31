// Package tagsync 把关系库点位映射中的设备与业务类型同步到已落库的
// TDengine 子表标签。
//
// 只处理已经存在子表的点位；未落库点位跳过，首次写入时由消息映射直接建出正确标签。
package tagsync

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"zero-service/common/iec104/asdutype"
	"zero-service/common/iec104/rawpoint"
	"zero-service/common/iec104/util"
	"zero-service/common/tsdbx"
	"zero-service/model"
)

// Result 标签同步结果计数。
type Result struct {
	// Synced 成功写入标签的已存在子表数。
	Synced int32
	// Skipped 映射不存在、类型未知或子表尚未落库而跳过的点位数。
	Skipped int32
}

// MappingFinder 按点位 ID 批量查询当前映射。
type MappingFinder interface {
	FindByPointIDs(ctx context.Context, pointIDs []string) ([]model.IecDevicePointMapping, error)
}

// TagStore 子表存在性检查与标签修改能力。
type TagStore interface {
	SubtableExists(ctx context.Context, stable, table string) (bool, error)
	SetSubtableTags(ctx context.Context, table string, tags ...tsdbx.TagValue) error
}

// Syncer 点位映射标签同步器。
type Syncer struct {
	mappings MappingFinder
	tags     TagStore
}

// NewSyncer 创建标签同步器。
func NewSyncer(mappings MappingFinder, tags TagStore) *Syncer {
	return &Syncer{mappings: mappings, tags: tags}
}

// Sync 按关系库当前映射同步点位 TDengine 子表标签。
//
// 点位映射不存在、point_type 未知或子表不存在时计入 Skipped；
// 单点同步失败会继续处理后续点位，并返回已成功计数与聚合错误。
func (s *Syncer) Sync(ctx context.Context, pointIDs []string) (Result, error) {
	var result Result
	if s == nil || s.mappings == nil || s.tags == nil {
		return result, errors.New("tagsync: syncer not initialized")
	}
	ids := normalizePointIDs(pointIDs)
	if len(ids) == 0 {
		return result, nil
	}

	rows, err := s.mappings.FindByPointIDs(ctx, ids)
	if err != nil {
		return result, fmt.Errorf("tagsync: load point mappings: %w", err)
	}
	byPointID := make(map[string]model.IecDevicePointMapping, len(rows))
	for _, row := range rows {
		if id := strings.TrimSpace(row.PointId); id != "" {
			byPointID[id] = row
		}
	}

	var errs []error
	for _, pointID := range ids {
		row, ok := byPointID[pointID]
		if !ok {
			result.Skipped++
			continue
		}
		stable, table, ok := resolvePointTable(row)
		if !ok {
			result.Skipped++
			continue
		}
		exists, err := s.tags.SubtableExists(ctx, stable, table)
		if err != nil {
			errs = append(errs, fmt.Errorf("point %s check subtable: %w", pointID, err))
			continue
		}
		if !exists {
			result.Skipped++
			continue
		}
		tags := []tsdbx.TagValue{
			{Name: "tag_device_id", Value: normalizeDeviceID(row.DeviceId)},
			{Name: "tag_business_type", Value: normalizeBusinessType(row.BusinessType)},
		}
		if err := s.tags.SetSubtableTags(ctx, table, tags...); err != nil {
			errs = append(errs, fmt.Errorf("point %s set tags: %w", pointID, err))
			continue
		}
		result.Synced++
	}
	if len(errs) > 0 {
		return result, errors.Join(errs...)
	}
	return result, nil
}

func normalizePointIDs(pointIDs []string) []string {
	out := make([]string, 0, len(pointIDs))
	seen := make(map[string]struct{}, len(pointIDs))
	for _, id := range pointIDs {
		id = strings.TrimSpace(id)
		if id == "" || !util.ValidPointID(id) {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}

// resolvePointTable 由映射 point_type、point_id 与绑定指纹推导子表名；
// 只接受监视方向已建模类型，未知类型或指纹非法返回 ok=false。
func resolvePointTable(row model.IecDevicePointMapping) (stable, table string, ok bool) {
	dataType := asdutype.DataType(row.PointType)
	if !asdutype.IsMonitoring(dataType) {
		return "", "", false
	}
	stable, _, ok = rawpoint.Stable(dataType)
	if !ok {
		return "", "", false
	}
	pointID := strings.TrimSpace(row.PointId)
	bindingHash := strings.TrimSpace(row.BindingHash)
	if !util.ValidBindingHash(bindingHash) {
		return "", "", false
	}
	table, ok = rawpoint.PointTable(stable, pointID, bindingHash)
	if !ok {
		return "", "", false
	}
	return stable, table, true
}

// normalizeDeviceID 与写入侧 resolveDeviceID 保持一致，非法或未分配统一落 __unassigned__。
func normalizeDeviceID(value string) string {
	value = strings.TrimSpace(value)
	if util.IsUnassigned(value, util.DeviceIDMaxBytes) ||
		util.ValidateTopicSegment("deviceId", value, util.DeviceIDMaxBytes) != nil {
		return util.Unassigned
	}
	return value
}

// normalizeBusinessType 与写入侧 resolveBusinessType 保持一致。
func normalizeBusinessType(value string) string {
	value = strings.TrimSpace(value)
	if util.IsUnassigned(value, util.BusinessTypeMaxBytes) {
		return util.Unassigned
	}
	return value
}

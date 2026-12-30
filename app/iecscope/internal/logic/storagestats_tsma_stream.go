package logic

import (
	"strings"

	"zero-service/app/iecscope/iecscope"
	"zero-service/common/tsdbx"
)

// normalizeStorageObjectName 校验 TSMA / 流名称：去空白、非空且符合表名标识符规则。
func normalizeStorageObjectName(label, value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", paramMissing("%s 不能为空", label)
	}
	if !stableNamePattern.MatchString(value) {
		return "", paramInvalid("%s 不合法: %s", label, value)
	}
	return value, nil
}

// buildStorageTsma 把 tsdbx TSMA 元数据映射为协议结构，并补齐关联流状态。
func buildStorageTsma(item tsdbx.TsmaInfo, streams map[string]tsdbx.StreamInfo) *iecscope.StorageTsma {
	out := &iecscope.StorageTsma{
		TsmaName:     item.TsmaName,
		DbName:       item.DBName,
		TableName:    item.TableName,
		TargetDb:     item.TargetDB,
		TargetStable: item.TargetStable,
		StreamName:   item.StreamName,
		CreateTime:   formatSecondTime(item.CreateTime),
		Interval:     item.Interval,
		CreateSql:    item.CreateSQL,
		FuncList:     item.FuncList,
	}
	if stream, ok := streams[item.StreamName]; ok {
		out.StreamStatus = stream.Status
		out.RealtimeLagMs = stream.RealtimeLagMs
	}
	return out
}

// buildStorageStream 把 tsdbx 流元数据映射为协议结构。
func buildStorageStream(item tsdbx.StreamInfo) *iecscope.StorageStream {
	return &iecscope.StorageStream{
		StreamName:                  item.StreamName,
		DbName:                      item.DBName,
		CreateTime:                  formatSecondTime(item.CreateTime),
		StreamId:                    item.StreamID,
		Sql:                         item.SQL,
		Status:                      item.Status,
		SnodeLeader:                 item.SnodeLeader,
		SnodeReplica:                item.SnodeReplica,
		Message:                     item.Message,
		ExternalSources:             item.ExternalSources,
		RealtimeLagMs:               item.RealtimeLagMs,
		InputRowsPerSec_1M:          item.InputRowsPerSec1m,
		OutputRowsPerSec_1M:         item.OutputRowsPerSec1m,
		RunnerResultLatencyAvg_1MMs: item.RunnerResultLatencyAvg1mMs,
		HistoryProgressPct:          item.HistoryProgressPct,
		Timezone:                    item.Timezone,
		FirstDayOfWeek:              item.FirstDayOfWeek,
	}
}

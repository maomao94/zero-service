package logic

import (
	"context"
	"testing"
	"time"

	"zero-service/app/iecscope/iecscope"
	"zero-service/app/iecscope/internal/svc"
	"zero-service/common/tsdbx"
)

// TestBuildStorageTsma 校验 TSMA 元数据映射及关联流状态回填。
func TestBuildStorageTsma(t *testing.T) {
	created := time.Date(2026, 12, 30, 10, 0, 0, 0, time.UTC)
	streams := map[string]tsdbx.StreamInfo{
		"s_tsma_count": {StreamName: "s_tsma_count", Status: "Running", RealtimeLagMs: 1200},
	}
	got := buildStorageTsma(tsdbx.TsmaInfo{
		TsmaName:     "tsma_count_1d",
		DBName:       "iec104",
		TableName:    "iec_measured_value_float",
		TargetDB:     "iec104",
		TargetStable: "tsma_count_1d_res",
		StreamName:   "s_tsma_count",
		CreateTime:   created,
		Interval:     "1d",
		CreateSQL:    "CREATE TSMA ...",
		FuncList:     "COUNT(ts)",
	}, streams)
	if got.GetTsmaName() != "tsma_count_1d" || got.GetTableName() != "iec_measured_value_float" ||
		got.GetTargetStable() != "tsma_count_1d_res" || got.GetInterval() != "1d" ||
		got.GetFuncList() != "COUNT(ts)" || got.GetStreamStatus() != "Running" ||
		got.GetRealtimeLagMs() != 1200 {
		t.Fatalf("unexpected tsma mapping: %+v", got)
	}
	if got.GetCreateTime() == "" {
		t.Fatal("createTime should be formatted")
	}

	// 未匹配到后台流时状态与延迟保持空/零值。
	missing := buildStorageTsma(tsdbx.TsmaInfo{TsmaName: "tsma2", StreamName: "s_missing"}, nil)
	if missing.GetStreamStatus() != "" || missing.GetRealtimeLagMs() != 0 {
		t.Fatalf("missing stream should leave status empty: %+v", missing)
	}
}

// TestBuildStorageStream 校验流元数据全字段映射。
func TestBuildStorageStream(t *testing.T) {
	created := time.Date(2026, 12, 30, 10, 0, 0, 0, time.UTC)
	got := buildStorageStream(tsdbx.StreamInfo{
		StreamName:                 "stat_stream",
		DBName:                     "iec104",
		CreateTime:                 created,
		StreamID:                   "123456789",
		SQL:                        "CREATE STREAM ...",
		Status:                     "Running",
		SnodeLeader:                1,
		SnodeReplica:               3,
		Message:                    "ok",
		ExternalSources:            2,
		RealtimeLagMs:              45,
		InputRowsPerSec1m:          12.5,
		OutputRowsPerSec1m:         3.5,
		RunnerResultLatencyAvg1mMs: 8.25,
		HistoryProgressPct:         100,
		Timezone:                   "Asia/Shanghai",
		FirstDayOfWeek:             1,
	})
	if got.GetStreamName() != "stat_stream" || got.GetStreamId() != "123456789" ||
		got.GetStatus() != "Running" || got.GetSnodeLeader() != 1 || got.GetSnodeReplica() != 3 ||
		got.GetRealtimeLagMs() != 45 || got.GetInputRowsPerSec_1M() != 12.5 ||
		got.GetOutputRowsPerSec_1M() != 3.5 || got.GetRunnerResultLatencyAvg_1MMs() != 8.25 ||
		got.GetHistoryProgressPct() != 100 || got.GetTimezone() != "Asia/Shanghai" ||
		got.GetFirstDayOfWeek() != 1 || got.GetCreateTime() == "" {
		t.Fatalf("unexpected stream mapping: %+v", got)
	}
}

// TestNormalizeStorageObjectName 校验 TSMA/流名称空白、空值与非法字符拦截。
func TestNormalizeStorageObjectName(t *testing.T) {
	for _, input := range []string{"", "  ", "bad-name", "a;drop", "a b"} {
		if _, err := normalizeStorageObjectName("tsmaName", input); err == nil {
			t.Fatalf("input %q should be rejected", input)
		}
	}
	name, err := normalizeStorageObjectName("streamName", "  stat_stream_1  ")
	if err != nil || name != "stat_stream_1" {
		t.Fatalf("normalize stream name = %q, %v", name, err)
	}
}

// TestListTsmaStreamPaginationValidation 校验 TSMA/流列表分页参数在访问数据库前被拦截。
func TestListTsmaStreamPaginationValidation(t *testing.T) {
	ctx := context.Background()
	svcCtx := &svc.ServiceContext{}
	tsmaLogic := NewListTsmasLogic(ctx, svcCtx)
	if _, err := tsmaLogic.ListTsmas(&iecscope.ListTsmasReq{PageSize: maxStorageListPageSize + 1}); err == nil {
		t.Fatal("tsma pageSize 超上限应返回错误")
	}
	if _, err := tsmaLogic.ListTsmas(&iecscope.ListTsmasReq{PageSize: -1}); err == nil {
		t.Fatal("tsma pageSize 为负数应返回错误")
	}
	if _, err := tsmaLogic.ListTsmas(&iecscope.ListTsmasReq{PageNum: 1 << 62, PageSize: 10}); err == nil {
		t.Fatal("tsma pageNum 溢出应返回错误")
	}
	streamLogic := NewListStreamsLogic(ctx, svcCtx)
	if _, err := streamLogic.ListStreams(&iecscope.ListStreamsReq{PageSize: maxStorageListPageSize + 1}); err == nil {
		t.Fatal("stream pageSize 超上限应返回错误")
	}
	if _, err := streamLogic.ListStreams(&iecscope.ListStreamsReq{PageSize: -1}); err == nil {
		t.Fatal("stream pageSize 为负数应返回错误")
	}
}

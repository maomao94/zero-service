package tsdbx

import (
	"context"
	"testing"
)

// TestApplyDiskUsage 校验 ins_disk_usage 的 KB 汇总值统一转换为字节，且磁盘合计不叠加压缩前的 raw_data。
func TestApplyDiskUsage(t *testing.T) {
	stats := &DatabaseStorageStats{}
	applyDiskUsage(stats, diskUsageRow{
		WalBytes:       100,
		DataBytes:      int64(200),
		TableMetaBytes: "50",
		CacheBytes:     uint64(10),
		SsBytes:        5,
		RawDataBytes:   500,
	})

	if stats.WalBytes != 100*1024 ||
		stats.DataBytes != 200*1024 ||
		stats.TableMetaBytes != 50*1024 ||
		stats.CacheBytes != 10*1024 ||
		stats.SsBytes != 5*1024 ||
		stats.RawDataBytes != 500*1024 {
		t.Fatalf("unexpected disk usage bytes: %+v", stats)
	}
	if want := int64((100 + 200 + 50 + 10 + 5) * 1024); stats.TotalBytes != want {
		t.Fatalf("totalBytes = %d, want %d", stats.TotalBytes, want)
	}
}

// TestParseStableStorageStats 校验 ins_table_fixed_distributed 结果行字段解析与类型转换。
func TestParseStableStorageStats(t *testing.T) {
	stats := parseStableStorageStats(Row{
		"total_size":        int64(1048576),
		"compression_ratio": float64(2.5),
		"total_blocks":      int64(12),
		"average_size":      "8192",
		"block_rows":        uint64(100000),
		"avg_rows":          512.5,
		"in_mem_rows":       int64(7),
		"stt_rows":          int64(3),
		"total_filesets":    int64(4),
		"total_vgroups":     int32(2),
		"row_size":          int64(120),
	})
	if stats.DataSizeBytes != 1048576 ||
		stats.CompressionRatio != 2.5 ||
		stats.TotalBlocks != 12 ||
		stats.AverageBlockSizeBytes != 8192 ||
		stats.BlockRows != 100000 ||
		stats.AvgRowsPerBlock != 512.5 ||
		stats.InMemRows != 7 ||
		stats.SttRows != 3 ||
		stats.TotalFilesets != 4 ||
		stats.TotalVgroups != 2 ||
		stats.RowSizeBytes != 120 {
		t.Fatalf("unexpected stable storage stats: %+v", stats)
	}
	if empty := parseStableStorageStats(nil); empty != (StableStorageStats{}) {
		t.Fatalf("nil row should produce zero stats: %+v", empty)
	}
}

// TestStableStorageStatsRejectsInvalidStable 校验非法超表名在查询前被拦截。
func TestStableStorageStatsRejectsInvalidStable(t *testing.T) {
	if _, err := (&DB{}).StableStorageStats(context.Background(), "bad-name"); err == nil {
		t.Fatal("invalid stable should be rejected")
	}
}

// TestApplyDiskUsageNil 校验 NULL 汇总值转换为 0。
func TestApplyDiskUsageNil(t *testing.T) {
	stats := &DatabaseStorageStats{}
	applyDiskUsage(stats, diskUsageRow{})
	if stats.TotalBytes != 0 || stats.RawDataBytes != 0 {
		t.Fatalf("nil disk usage should be zero: %+v", stats)
	}
}

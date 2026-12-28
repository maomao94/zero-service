package tsdbx

import "testing"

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

// TestApplyDiskUsageNil 校验 NULL 汇总值转换为 0。
func TestApplyDiskUsageNil(t *testing.T) {
	stats := &DatabaseStorageStats{}
	applyDiskUsage(stats, diskUsageRow{})
	if stats.TotalBytes != 0 || stats.RawDataBytes != 0 {
		t.Fatalf("nil disk usage should be zero: %+v", stats)
	}
}

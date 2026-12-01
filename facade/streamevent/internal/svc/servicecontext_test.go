package svc

import (
	"path/filepath"
	"testing"

	"zero-service/facade/streamevent/internal/config"

	"github.com/zeromicro/go-zero/core/service"
)

func TestNewServiceContextAutoMigratesDevicePointMapping(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "default.db")

	var c config.Config
	c.Mode = service.DevMode
	c.TaosDB.DataSource = "taos://root:taosdata@127.0.0.1:6041/iec104"
	c.DB.DataSource = "file:" + dbPath + "?_busy_timeout=5000&_journal_mode=WAL"

	svcCtx := NewServiceContext(c)
	if svcCtx.DevicePointMappingStore == nil {
		t.Fatal("DevicePointMappingStore is nil")
	}

	var columns int64
	if err := svcCtx.DB.Raw(
		"select count(*) from pragma_table_info('device_point_mapping') where name = ?", "is_deleted",
	).Scan(&columns).Error; err != nil {
		t.Fatalf("query device_point_mapping columns: %v", err)
	}
	if columns != 1 {
		t.Fatalf("is_deleted column count = %d, want 1", columns)
	}
}

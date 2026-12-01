package config

import (
	"testing"
	"time"

	"github.com/zeromicro/go-zero/core/conf"
)

func TestTaosDBDefaults(t *testing.T) {
	var c Config
	err := conf.LoadFromYamlBytes([]byte(`
Name: streamevent
ListenOn: 127.0.0.1:11006
TaosDB:
  DataSource: taos://root:taosdata@127.0.0.1:6041/iec104?timezone=Asia%2FShanghai
DB:
  DataSource: file:./default.db
`), &c)
	if err != nil {
		t.Fatal(err)
	}
	if c.TaosDB.DataSource == "" {
		t.Fatal("TaosDB.DataSource was not loaded")
	}
	if c.TaosDB.MaxOpenConns != 16 {
		t.Fatalf("unexpected MaxOpenConns %d", c.TaosDB.MaxOpenConns)
	}
	if c.TaosDB.MaxIdleConns != 4 {
		t.Fatalf("unexpected MaxIdleConns %d", c.TaosDB.MaxIdleConns)
	}
	if c.TaosDB.ConnMaxLifetime != 30*time.Minute {
		t.Fatalf("unexpected ConnMaxLifetime %s", c.TaosDB.ConnMaxLifetime)
	}
	if c.TaosDB.ConnMaxIdleTime != 5*time.Minute {
		t.Fatalf("unexpected ConnMaxIdleTime %s", c.TaosDB.ConnMaxIdleTime)
	}
	if c.TaosDB.DBName != "default" {
		t.Fatalf("unexpected DBName %q", c.TaosDB.DBName)
	}
}

package dbx

import (
	"database/sql"
	"testing"
	"time"

	"github.com/doug-martin/goqu/v9"
	"github.com/taosdata/driver-go/v3/taosWS"
)

func TestParseDatabaseType(t *testing.T) {
	tests := []struct {
		name string
		dsn  string
		want DatabaseType
	}{
		{"tdengine", "taos://root:taosdata@localhost:6041/?timezone=Asia%2FShanghai", DatabaseTypeTAOS},
		{"tdengine with database", "taos://root:taosdata@localhost:6041/iec104", DatabaseTypeTAOS},
		{"tdengine legacy dsn without prefix", "root:taosdata@ws(localhost:6041)/", DatabaseTypeMySQL},
		{"mysql", "root:pass@tcp(127.0.0.1:3306)/zero", DatabaseTypeMySQL},
		{"postgres", "postgres://user:pass@localhost:5432/zero", DatabaseTypePostgres},
		{"postgresql", "postgresql://user:pass@localhost:5432/zero", DatabaseTypePostgres},
		{"sqlite", "file:./model/sql/default.db?_busy_timeout=5000", DatabaseTypeSQLite},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ParseDatabaseType(tt.dsn); got != tt.want {
				t.Fatalf("ParseDatabaseType(%q) = %s, want %s", tt.dsn, got, tt.want)
			}
		})
	}
}

func TestParseTaosDSN(t *testing.T) {
	tests := []struct {
		name string
		dsn  string
		want string
	}{
		{
			name: "with auth and empty database",
			dsn:  "taos://root:taosdata@localhost:6041/?timezone=Asia%2FShanghai",
			want: "root:taosdata@ws(localhost:6041)/?timezone=Asia%2FShanghai",
		},
		{
			name: "with auth and database",
			dsn:  "taos://root:pass@tdengine:6041/iec104?timezone=Asia%2FShanghai",
			want: "root:pass@ws(tdengine:6041)/iec104?timezone=Asia%2FShanghai",
		},
		{
			name: "full driver params passthrough",
			dsn:  "taos://root:taosdata@127.0.0.1:6041/iec104?timezone=Asia%2FShanghai&readTimeout=30s&writeTimeout=10s&autoReconnect=true&reconnectIntervalMs=2000&reconnectRetryCount=3",
			want: "root:taosdata@ws(127.0.0.1:6041)/iec104?timezone=Asia%2FShanghai&readTimeout=30s&writeTimeout=10s&autoReconnect=true&reconnectIntervalMs=2000&reconnectRetryCount=3",
		},
		{
			name: "without auth",
			dsn:  "taos://localhost:6041/iec104",
			want: "ws(localhost:6041)/iec104",
		},
		{
			name: "ipv6 host",
			dsn:  "taos://root:taosdata@[::1]:6041/iec104",
			want: "root:taosdata@ws([::1]:6041)/iec104",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseTaosDSN(tt.dsn)
			if err != nil {
				t.Fatalf("ParseTaosDSN(%q) error: %v", tt.dsn, err)
			}
			if got != tt.want {
				t.Fatalf("ParseTaosDSN(%q) = %q, want %q", tt.dsn, got, tt.want)
			}
		})
	}
}

func TestTaosDriverRegistered(t *testing.T) {
	for _, name := range sql.Drivers() {
		if name == taosDriverName {
			return
		}
	}
	t.Fatalf("driver %q not registered, got %v", taosDriverName, sql.Drivers())
}

func TestParseTaosDSNMatchesDriverSDK(t *testing.T) {
	projectDSN := "taos://root:taosdata@127.0.0.1:6041/iec104" +
		"?timezone=Asia%2FShanghai&readTimeout=30s&writeTimeout=10s" +
		"&autoReconnect=true&reconnectIntervalMs=2000&reconnectRetryCount=3"

	driverDSN, err := ParseTaosDSN(projectDSN)
	if err != nil {
		t.Fatalf("ParseTaosDSN() error: %v", err)
	}

	cfg, err := taosWS.ParseDSN(driverDSN)
	if err != nil {
		t.Fatalf("taosWS.ParseDSN(%q) error: %v", driverDSN, err)
	}

	if cfg.Net != "ws" || cfg.Addr != "127.0.0.1" || cfg.Port != 6041 {
		t.Fatalf("unexpected endpoint: net=%q addr=%q port=%d", cfg.Net, cfg.Addr, cfg.Port)
	}
	if cfg.User != "root" || cfg.Passwd != "taosdata" || cfg.DbName != "iec104" {
		t.Fatalf("unexpected auth/db: user=%q pass=%q db=%q", cfg.User, cfg.Passwd, cfg.DbName)
	}
	if cfg.ReadTimeout != 30*time.Second || cfg.WriteTimeout != 10*time.Second {
		t.Fatalf("unexpected timeouts: read=%s write=%s", cfg.ReadTimeout, cfg.WriteTimeout)
	}
	if !cfg.AutoReconnect || cfg.ReconnectIntervalMs != 2000 || cfg.ReconnectRetryCount != 3 {
		t.Fatalf("unexpected reconnect config: auto=%v interval=%d retry=%d",
			cfg.AutoReconnect, cfg.ReconnectIntervalMs, cfg.ReconnectRetryCount)
	}
	if cfg.Timezone == nil || cfg.Timezone.String() != "Asia/Shanghai" {
		t.Fatalf("unexpected timezone: %v", cfg.Timezone)
	}
}

func TestParseTaosDSNRejectsInvalid(t *testing.T) {
	tests := []string{
		"postgres://user:pass@localhost:5432/zero",
		"taos://root:taosdata@localhost:6041",
		"taos://root:taosdata@/iec104",
	}

	for _, dsn := range tests {
		t.Run(dsn, func(t *testing.T) {
			if _, err := ParseTaosDSN(dsn); err == nil {
				t.Fatalf("ParseTaosDSN(%q) want error, got nil", dsn)
			}
		})
	}
}

func TestGoquDialectRegistration(t *testing.T) {
	for _, dbType := range []DatabaseType{DatabaseTypeSQLite, DatabaseTypeTAOS} {
		t.Run(string(dbType), func(t *testing.T) {
			if got := goqu.GetDialect(string(dbType)).Dialect(); got != string(dbType) {
				t.Fatalf("goqu dialect %q not registered, got %q", dbType, got)
			}
		})
	}
}

func TestNewQoquSQLite(t *testing.T) {
	database, err := NewQoqu("file:dbx_test?mode=memory&cache=shared")
	if err != nil {
		t.Fatalf("NewQoqu() error: %v", err)
	}
	if got := database.Dialect(); got != string(DatabaseTypeSQLite) {
		t.Fatalf("NewQoqu() dialect = %q, want %q", got, DatabaseTypeSQLite)
	}
}

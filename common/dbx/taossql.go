package dbx

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"fmt"
	"strings"
	"time"

	"github.com/taosdata/driver-go/v3/taosWS"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

const (
	taosScheme     = "taos://"
	taosDriverName = "taosWS"

	// taosEnableSmaOptimizeSQL 每个新连接开启 TSMA 查询透明优化；
	// querySmaOptimize 是 LOCAL 会话参数，TDengine 默认值为 0。
	taosEnableSmaOptimizeSQL = "ALTER LOCAL 'querySmaOptimize' '1'"

	defaultTaosMaxOpenConns    = 16
	defaultTaosMaxIdleConns    = 4
	defaultTaosConnMaxLifetime = 30 * time.Minute
	defaultTaosConnMaxIdleTime = 5 * time.Minute
)

// TaosConf TDengine 连接配置，可直接嵌入 go-zero 服务配置复用：
//
//	type Config struct {
//		TaosDB dbx.TaosConf
//	}
//
// 连接池参数通过 json default 提供默认值；不经 conf 加载而直接构造时，
// NewTaosWithConf 仍按相同内置默认值兜底。
//
// 驱动级参数（写在 DataSource 查询串中，driver-go taosWS 原生支持）：
//
//	timezone=Asia%2FShanghai  会话时区，IANA 名称需 URL 编码
//	readTimeout=30s           读超时，驱动默认 5m
//	writeTimeout=10s          写超时，驱动默认 10s
//	autoReconnect=true        断线自动重连，驱动默认 false
//	reconnectIntervalMs=2000  重连间隔（毫秒），驱动默认 2000
//	reconnectRetryCount=3     重连次数，驱动默认 3
//	chanLength=1              消息通道长度，驱动默认 1
//	enableCompression=false   传输压缩，驱动默认 false
//	adapterHa=false           taosAdapter 高可用，驱动默认 false
//
// 连接池参数（database/sql 层，DSN 不支持，只能通过本结构体设置）：
//
//	MaxOpenConns / MaxIdleConns / ConnMaxLifetime / ConnMaxIdleTime
type TaosConf struct {
	// DataSource 项目统一的 taos:// DSN：
	//   taos://user:pass@host:6041/db?timezone=Asia%2FShanghai&readTimeout=30s
	DataSource string
	// 最大打开连接数，默认 16。
	MaxOpenConns int `json:",optional,default=16"`
	// 最大空闲连接数，默认 4。
	MaxIdleConns int `json:",optional,default=4"`
	// 连接最大生命周期，默认 30m；设为负值表示不回收。
	ConnMaxLifetime time.Duration `json:",optional,default=30m"`
	// 空闲连接最大存活时间，默认 5m；设为负值表示不回收。
	ConnMaxIdleTime time.Duration `json:",optional,default=5m"`
}

// ParseTaosDSN 将项目统一的 taos:// DSN 转换为 driver-go 的驱动 DSN。
//
// 项目格式：taos://user:pass@host:6041/db?timezone=Asia%2FShanghai
// 驱动格式：user:pass@ws(host:6041)/db?timezone=Asia%2FShanghai
func ParseTaosDSN(datasource string) (string, error) {
	datasource = strings.TrimSpace(datasource)
	scheme, rest, ok := strings.Cut(datasource, "://")
	if !ok || !strings.EqualFold(scheme, "taos") {
		return "", fmt.Errorf("invalid taos dsn %q: must start with %s", datasource, taosScheme)
	}

	slash := strings.Index(rest, "/")
	if slash < 0 {
		return "", fmt.Errorf("invalid taos dsn %q: missing slash before database name", datasource)
	}

	auth := ""
	hostAndPath := rest
	if at := strings.LastIndex(rest, "@"); at >= 0 && at < slash {
		auth = rest[:at+1]
		hostAndPath = rest[at+1:]
	}

	host, tail, ok := strings.Cut(hostAndPath, "/")
	if !ok || host == "" {
		return "", fmt.Errorf("invalid taos dsn %q: missing host", datasource)
	}

	return auth + "ws(" + host + ")/" + tail, nil
}

// NewTaos 创建 TDengine 连接，使用默认连接池配置。
func NewTaos(datasource string, opts ...sqlx.SqlOption) sqlx.SqlConn {
	return NewTaosWithConf(TaosConf{DataSource: datasource}, opts...)
}

// NewTaosWithConf 创建带连接池配置的 TDengine 连接。
// 驱动级超时/重连参数请写在 DataSource 查询串中。
func NewTaosWithConf(conf TaosConf, opts ...sqlx.SqlOption) sqlx.SqlConn {
	dsn, err := ParseTaosDSN(conf.DataSource)
	logx.Must(err)

	base, err := (taosWS.TDengineDriver{}).OpenConnector(dsn)
	logx.Must(err)
	db := sql.OpenDB(taosSmaOptimizeConnector{Connector: base})
	// 以下 4 个是 database/sql 连接池参数，driver-go DSN 不支持，只能通过 SetXxx 设置。
	// MaxOpenConns 最大打开连接数，默认 16。
	db.SetMaxOpenConns(intOrDefault(conf.MaxOpenConns, defaultTaosMaxOpenConns))
	// MaxIdleConns 最大空闲连接数，默认 4。
	db.SetMaxIdleConns(intOrDefault(conf.MaxIdleConns, defaultTaosMaxIdleConns))
	// ConnMaxLifetime 连接最大生命周期，默认 30m。
	db.SetConnMaxLifetime(durationOrDefault(conf.ConnMaxLifetime, defaultTaosConnMaxLifetime))
	// ConnMaxIdleTime 空闲连接最大存活时间，默认 5m。
	db.SetConnMaxIdleTime(durationOrDefault(conf.ConnMaxIdleTime, defaultTaosConnMaxIdleTime))

	return sqlx.NewSqlConnFromDB(db, opts...)
}

// taosSmaOptimizeConnector 在每条新 TDengine 连接建立后开启 TSMA 查询优化。
// querySmaOptimize 仅对当前会话生效，连接池新建连接时需要重新设置；
// 设置失败不阻断连接建立，只记录错误，避免旧版本或受限账号导致服务不可用。
type taosSmaOptimizeConnector struct {
	driver.Connector
}

func (c taosSmaOptimizeConnector) Connect(ctx context.Context) (driver.Conn, error) {
	conn, err := c.Connector.Connect(ctx)
	if err != nil {
		return nil, err
	}
	execer, ok := conn.(driver.ExecerContext)
	if !ok {
		return conn, nil
	}
	if _, err := execer.ExecContext(ctx, taosEnableSmaOptimizeSQL, nil); err != nil {
		logx.WithContext(ctx).Errorf("enable tsma querySmaOptimize failed | 开启 TSMA 查询优化失败, error: %v", err)
	}
	return conn, nil
}

func intOrDefault(value, def int) int {
	if value == 0 {
		return def
	}
	return value
}

func durationOrDefault(value, def time.Duration) time.Duration {
	if value == 0 {
		return def
	}
	return value
}

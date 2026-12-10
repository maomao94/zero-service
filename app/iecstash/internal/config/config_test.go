package config

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/zeromicro/go-zero/core/conf"
)

func TestLoadExampleConfig(t *testing.T) {
	var c Config
	path := filepath.Join("..", "..", "etc", "iecstash.yaml")
	if err := conf.Load(path, &c); err != nil {
		t.Fatalf("load example config: %v", err)
	}

	if !c.Sink.Grpc.Enable || !c.Sink.Tsdb.Enable {
		t.Fatalf("example config should enable both sinks, got %+v", c.Sink)
	}
	if c.Sink.Grpc.ChunkBytes != 1048576 || c.Sink.Grpc.FlushInterval != 200*time.Millisecond {
		t.Fatalf("unexpected grpc sink config %+v", c.Sink.Grpc)
	}
	if c.Sink.Tsdb.Type != "tdengine" {
		t.Fatalf("unexpected tsdb type %q", c.Sink.Tsdb.Type)
	}
	if c.Sink.Tsdb.DBName != "iec104" {
		t.Fatalf("unexpected tsdb db %q", c.Sink.Tsdb.DBName)
	}
	if c.Sink.Tsdb.MaxRowsPerStmt != 800 || c.Sink.Tsdb.MaxSQLBytes != 524288 {
		t.Fatalf("unexpected tsdb batch config %+v", c.Sink.Tsdb.Config)
	}
	if c.Sink.Tsdb.WriteConcurrency != 4 {
		t.Fatalf("unexpected WriteConcurrency %d", c.Sink.Tsdb.WriteConcurrency)
	}
	if c.Sink.Tsdb.ChunkBytes != 262144 || c.Sink.Tsdb.FlushInterval != 100*time.Millisecond {
		t.Fatalf("unexpected tsdb sink chunk config %+v", c.Sink.Tsdb)
	}
	if c.Sink.Grpc.SkipUnassigned || c.Sink.Tsdb.SkipUnassigned {
		t.Fatal("example config should keep unassigned asdu by default")
	}
	if c.KafkaASDUConfig.CommitInOrder {
		t.Fatal("CommitInOrder only orders commits, not handler execution; use Consumers=1/Processors=1")
	}
	if c.KafkaASDUConfig.Consumers != 1 || c.KafkaASDUConfig.Processors != 1 {
		t.Fatalf("ordered consumption requires Consumers=1 and Processors=1, got %d/%d",
			c.KafkaASDUConfig.Consumers, c.KafkaASDUConfig.Processors)
	}
	if c.KafkaASDUConfig.Offset != "last" {
		t.Fatalf("unexpected offset %q", c.KafkaASDUConfig.Offset)
	}
}

func TestSinkDefaults(t *testing.T) {
	var c Config
	if err := conf.LoadFromYamlBytes([]byte(`
Name: iecstash
ListenOn: 127.0.0.1:11008
KafkaASDUConfig:
  Brokers: [127.0.0.1:9094]
  Topic: asdu
  Group: iec-stash
Sink:
  Tsdb:
    Enable: true
    DBName: iec104
    DataSource: taos://root:taosdata@127.0.0.1:6041/iec104?timezone=Asia%2FShanghai
`), &c); err != nil {
		t.Fatal(err)
	}
	if c.Sink.Grpc.Enable {
		t.Fatal("grpc sink should be disabled by default")
	}
	if c.Sink.Tsdb.ChunkBytes != 262144 || c.Sink.Tsdb.FlushInterval != 100*time.Millisecond {
		t.Fatalf("unexpected tsdb sink defaults %+v", c.Sink.Tsdb)
	}
	if c.Sink.Tsdb.MaxRowsPerStmt != 800 || c.Sink.Tsdb.MaxSQLBytes != 1048576 {
		t.Fatalf("unexpected tsdb config defaults %+v", c.Sink.Tsdb.Config)
	}
	if c.Sink.Grpc.SkipUnassigned || c.Sink.Tsdb.SkipUnassigned {
		t.Fatal("SkipUnassigned should default to false for both sinks")
	}
}

func TestSinkSkipUnassignedPerChannel(t *testing.T) {
	var c Config
	if err := conf.LoadFromYamlBytes([]byte(`
Name: iecstash
ListenOn: 127.0.0.1:11008
KafkaASDUConfig:
  Brokers: [127.0.0.1:9094]
  Topic: asdu
  Group: iec-stash
Sink:
  Grpc:
    Enable: true
    SkipUnassigned: false
    StreamEventConf:
      Endpoints: [127.0.0.1:21009]
  Tsdb:
    Enable: true
    SkipUnassigned: true
    DBName: iec104
    DataSource: taos://root:taosdata@127.0.0.1:6041/iec104?timezone=Asia%2FShanghai
`), &c); err != nil {
		t.Fatal(err)
	}
	if c.Sink.Grpc.SkipUnassigned {
		t.Fatal("grpc SkipUnassigned should stay false")
	}
	if !c.Sink.Tsdb.SkipUnassigned {
		t.Fatal("tsdb SkipUnassigned should be loaded from yaml")
	}
}

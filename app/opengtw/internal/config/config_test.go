package config

import (
	"testing"

	"github.com/zeromicro/go-zero/core/conf"
)

func TestNacosDiscoveryConfig(t *testing.T) {
	var c Config
	if err := conf.LoadFromYamlBytes([]byte(`
Name: opengtw
Port: 11005
JwtAuth:
  AccessSecret: example-only
NacosConfig:
  IsRegister: true
  ServiceName: opengtw
OpenApiConf:
  Target: nacos://127.0.0.1:8848/openapi.rpc?namespaceid=public
`), &c); err != nil {
		t.Fatal(err)
	}
	if !c.NacosConfig.IsRegister || c.NacosConfig.ServiceName != "opengtw" {
		t.Fatal("Nacos registration config was not loaded")
	}
	target, err := c.OpenApiConf.BuildTarget()
	if err != nil || target != "nacos://127.0.0.1:8848/openapi.rpc?namespaceid=public" {
		t.Fatalf("unexpected discovery target %q: %v", target, err)
	}
}

func TestFileConfigDefaults(t *testing.T) {
	var c FileConfig
	if c.EffectiveRootPath() != DefaultFileRootPath {
		t.Fatalf("root = %q", c.EffectiveRootPath())
	}
	if c.EffectiveMaxSize() != DefaultFileMaxSize {
		t.Fatalf("max size = %d", c.EffectiveMaxSize())
	}
	if c.EffectiveTicketTTL() != DefaultFileTicketTTL {
		t.Fatalf("ttl = %d", c.EffectiveTicketTTL())
	}
	if c.EffectiveDownloadUrl() != DefaultFileDownloadUrl {
		t.Fatalf("download url = %q", c.EffectiveDownloadUrl())
	}
	if c.EffectiveTicketSecret("jwt-secret") != "jwt-secret" {
		t.Fatalf("ticket secret fallback = %q", c.EffectiveTicketSecret("jwt-secret"))
	}
	if prefixes := c.EffectiveSharedDownloadPrefixes(); len(prefixes) != 2 ||
		prefixes[0] != "iecscope/temp/exports" || prefixes[1] != "iecscope/import-sources" {
		t.Fatalf("default shared prefixes = %v", prefixes)
	}
	c.TicketSecret = "file-secret"
	if c.EffectiveTicketSecret("jwt-secret") != "file-secret" {
		t.Fatalf("ticket secret = %q", c.EffectiveTicketSecret("jwt-secret"))
	}
	c.MaxSize = MaxFileUploadSize + 1
	if c.EffectiveMaxSize() != MaxFileUploadSize {
		t.Fatalf("capped max size = %d, want %d", c.EffectiveMaxSize(), MaxFileUploadSize)
	}
}

func TestFileConfigDefaultsFromYaml(t *testing.T) {
	var c Config
	err := conf.LoadFromYamlBytes([]byte(`
Name: opengtw
Port: 11005
JwtAuth:
  AccessSecret: example-only
OpenApiConf:
  Endpoints:
    - 127.0.0.1:21018
File: {}
`), &c)
	if err != nil {
		t.Fatal(err)
	}
	if c.File.RootPath != DefaultFileRootPath || c.File.MaxSize != DefaultFileMaxSize ||
		c.File.TicketTTL != DefaultFileTicketTTL || c.File.DownloadUrl != DefaultFileDownloadUrl {
		t.Fatalf("file defaults = %+v", c.File)
	}
}

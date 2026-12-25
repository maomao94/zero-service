package config

import (
	"testing"
	"time"

	"github.com/zeromicro/go-zero/core/conf"
)

func TestSharedRootPathFromYaml(t *testing.T) {
	var c Config
	err := conf.LoadFromYamlBytes([]byte(`
Name: iecscope.rpc
ListenOn: 0.0.0.0:21019
Mode: dev
Import: {}
MqttConfig:
  Broker:
    - tcp://127.0.0.1:1883
Export: {}
`), &c)
	if err != nil {
		t.Fatal(err)
	}
	if c.RootPath != "/opt/nfs" || c.EffectiveRootPath() != "/opt/nfs" {
		t.Fatalf("root path defaults = (%q,%q)", c.RootPath, c.EffectiveRootPath())
	}
	c.RootPath = "  "
	if c.EffectiveRootPath() != "/opt/nfs" {
		t.Fatalf("effective root path fallback = %q", c.EffectiveRootPath())
	}
	c.RootPath = " /data/nfs "
	if c.EffectiveRootPath() != "/data/nfs" {
		t.Fatalf("effective root path = %q", c.EffectiveRootPath())
	}
}

func TestImportConfigDefaultsFromYaml(t *testing.T) {
	var c Config
	err := conf.LoadFromYamlBytes([]byte(`
Name: iecscope.rpc
ListenOn: 0.0.0.0:21019
Mode: dev
Import: {}
MqttConfig:
  Broker:
    - tcp://127.0.0.1:1883
`), &c)
	if err != nil {
		t.Fatal(err)
	}
	if c.Import.PathPrefix != "iecscope/tmp/imports" ||
		c.Import.FileRetention != 7*24*time.Hour || c.Import.MaxRows != 200000 ||
		c.Import.MaxConcurrent != 5 || c.Import.EffectiveMaxConcurrent() != 5 ||
		c.Import.MaxFileBytes != 104857600 || c.Import.DownloadTimeout != 5*time.Minute {
		t.Fatalf("import defaults = %+v", c.Import)
	}
}

func TestExportConfigDefaultsFromYaml(t *testing.T) {
	var c Config
	err := conf.LoadFromYamlBytes([]byte(`
Name: iecscope.rpc
ListenOn: 0.0.0.0:21019
Mode: dev
Export: {}
MqttConfig:
  Broker:
    - tcp://127.0.0.1:1883
`), &c)
	if err != nil {
		t.Fatal(err)
	}
	if c.Export.PathPrefix != "iecscope/tmp/exports" ||
		c.Export.MaxRows != 1000000 || c.Export.BatchSize != 1000 ||
		c.Export.MaxConcurrent != 5 || c.Export.EffectiveMaxConcurrent() != 5 ||
		c.Export.FileRetention != 7*24*time.Hour || c.Export.SweepInterval != 10*time.Minute {
		t.Fatalf("export defaults = %+v", c.Export)
	}
}

func TestMqttConfigRequiredFromYaml(t *testing.T) {
	var c Config
	err := conf.LoadFromYamlBytes([]byte(`
Name: iecscope.rpc
ListenOn: 0.0.0.0:21019
Mode: dev
Import: {}
Export: {}
`), &c)
	if err == nil {
		t.Fatal("missing MqttConfig should fail config loading")
	}
}

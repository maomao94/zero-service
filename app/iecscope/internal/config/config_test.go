package config

import (
	"testing"
	"time"

	"github.com/zeromicro/go-zero/core/conf"
)

func TestImportConfigDefaultsFromYaml(t *testing.T) {
	var c Config
	err := conf.LoadFromYamlBytes([]byte(`
Name: iecscope.rpc
ListenOn: 0.0.0.0:21019
Mode: dev
Import: {}
`), &c)
	if err != nil {
		t.Fatal(err)
	}
	if c.Import.ErrorFileRootPath != "/opt/nfs" || c.Import.ErrorFilePathPrefix != "iecscope/temp/import-errors" ||
		c.Import.SourceFileRootPath != "/opt/nfs" || c.Import.SourceFilePathPrefix != "iecscope/import-sources" ||
		c.Import.FileRetention != 7*24*time.Hour || c.Import.MaxRows != 200000 {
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
`), &c)
	if err != nil {
		t.Fatal(err)
	}
	if c.Export.RootPath != "/opt/nfs" || c.Export.PathPrefix != "iecscope/temp/exports" ||
		c.Export.MaxRows != 1000000 || c.Export.BatchSize != 1000 ||
		c.Export.FileRetention != 7*24*time.Hour || c.Export.SweepInterval != 10*time.Minute {
		t.Fatalf("export defaults = %+v", c.Export)
	}
}

package logic

import (
	"context"
	"strings"
	"testing"

	"zero-service/app/iecscope/iecscope"
	"zero-service/app/iecscope/internal/svc"
)

func TestValidateRawSQL(t *testing.T) {
	valid := []string{
		"SELECT COUNT(*) FROM iec104.iec_single_point",
		"select tag_station, count(*) from `iec104`.`iec_measured_value_float` group by tag_station",
	}
	for _, statement := range valid {
		if _, err := validateRawSQL(statement, "iec104"); err != nil {
			t.Fatalf("validateRawSQL(%q) error = %v", statement, err)
		}
	}

	invalid := []string{
		"",
		"INSERT INTO iec104.iec_single_point VALUES (1)",
		"SELECT * FROM iec104.iec_single_point; DROP TABLE iec104.iec_single_point",
		"SELECT * FROM information_schema.ins_tables",
		"SELECT * FROM iec104.other_table",
		"SELECT * FROM otherdb.iec_single_point",
		"SHOW DATABASES",
		"SELECT * INTO iec104.iec_copy FROM iec104.iec_single_point",
		"SELECT * FROM iec104.iec_single_point -- 注释",
		strings.Repeat("a", maxRawSQLLength+1),
	}
	for _, statement := range invalid {
		if _, err := validateRawSQL(statement, "iec104"); err == nil {
			t.Fatalf("validateRawSQL(%q) error = nil", statement)
		}
	}
}

func TestQueryRawDisabled(t *testing.T) {
	logic := NewQueryRawLogic(context.Background(), &svc.ServiceContext{})
	if _, err := logic.QueryRaw(&iecscope.QueryRawReq{Sql: "SELECT 1"}); err == nil {
		t.Fatal("QueryRaw() error = nil when disabled")
	}
}

package client

import (
	"strings"
	"testing"

	"github.com/wendy512/go-iecp5/asdu"
)

func TestGenTypeNameZh(t *testing.T) {
	cases := map[asdu.TypeID]string{
		asdu.M_SP_NA_1: "单点信息",
		asdu.M_ME_NC_1: "短浮点测量值",
		asdu.M_EI_NA_1: "初始化结束",
		asdu.C_SC_NA_1: "单点命令",
		asdu.C_SE_NC_1: "短浮点设点命令",
		asdu.C_IC_NA_1: "总召唤",
		asdu.C_TS_TA_1: "带CP56时标测试命令",
	}
	for typ, want := range cases {
		if got := GenTypeNameZh(typ); got != want {
			t.Fatalf("GenTypeNameZh(%d) = %q, want %q", typ, got, want)
		}
	}
	if got := GenTypeNameZh(asdu.TypeID(200)); !strings.Contains(got, "未知类型") {
		t.Fatalf("unexpected unknown type name: %q", got)
	}
}

func TestGenPointTypeName(t *testing.T) {
	cases := map[DataType]struct {
		en string
		zh string
	}{
		SinglePoint:         {"SinglePoint", "单点信息"},
		MeasuredValueFloat:  {"MeasuredValueFloat", "短浮点测量值"},
		SetSingleCommand:    {"SetSingleCommand", "单点命令"},
		EndOfInitialization: {"EndOfInitialization", "初始化结束"},
	}
	for dataType, want := range cases {
		if got := GenPointTypeName(dataType); got != want.en {
			t.Fatalf("GenPointTypeName(%d) = %q, want %q", dataType, got, want.en)
		}
		if got := GenPointTypeNameZh(dataType); got != want.zh {
			t.Fatalf("GenPointTypeNameZh(%d) = %q, want %q", dataType, got, want.zh)
		}
	}
}

func TestGetAllTypeCh(t *testing.T) {
	items := GetAllTypeCh()
	if len(items) == 0 {
		t.Fatal("expected non-empty type ch list")
	}

	seen := make(map[int]struct{}, len(items))
	for _, item := range items {
		if _, ok := seen[item.AsduTypeId]; ok {
			t.Fatalf("duplicate asduTypeId: %d", item.AsduTypeId)
		}
		seen[item.AsduTypeId] = struct{}{}
		if item.Asdu == "" || item.AsduTypeCh == "" || item.PointTypeName == "" || item.PointTypeCh == "" {
			t.Fatalf("incomplete type ch item: %+v", item)
		}
	}

	single := GetTypeCh(asdu.M_SP_NA_1)
	if single.Asdu != "M_SP_NA_1" || single.AsduTypeCh != "单点信息" ||
		single.PointType != int(SinglePoint) || single.PointTypeCh != "单点信息" {
		t.Fatalf("unexpected M_SP_NA_1 mapping: %+v", single)
	}
}

func TestGenCOTNameZh(t *testing.T) {
	cases := map[asdu.Cause]string{
		asdu.Spontaneous:    "突发/自发",
		asdu.Activation:     "激活",
		asdu.ActivationCon:  "激活确认",
		asdu.ActivationTerm: "激活终止",
	}
	for cause, want := range cases {
		if got := GenCOTNameZh(cause); got != want {
			t.Fatalf("GenCOTNameZh(%d) = %q, want %q", cause, got, want)
		}
	}
}

func TestGetAllCOTCh(t *testing.T) {
	items := GetAllCOTCh()
	if len(items) == 0 {
		t.Fatal("expected non-empty cot ch list")
	}

	seen := make(map[int]struct{}, len(items))
	for _, item := range items {
		if _, ok := seen[item.Cause]; ok {
			t.Fatalf("duplicate cot cause: %d", item.Cause)
		}
		seen[item.Cause] = struct{}{}
		if item.Name == "" || item.NameZh == "" {
			t.Fatalf("incomplete cot ch item: %+v", item)
		}
	}

	spontaneous := GetCOTCh(asdu.Spontaneous)
	if spontaneous.Cause != int(asdu.Spontaneous) || spontaneous.Name != "Spontaneous" || spontaneous.NameZh != "突发/自发" {
		t.Fatalf("unexpected Spontaneous mapping: %+v", spontaneous)
	}

	interrogated := GetCOTCh(asdu.InterrogatedByStation)
	if interrogated.Name != "InterrogatedByStation" || interrogated.NameZh != "响应站召唤" {
		t.Fatalf("unexpected InterrogatedByStation mapping: %+v", interrogated)
	}

	unknown := GetCOTCh(asdu.Cause(200))
	if unknown.Cause != 200 || unknown.Name != "Unknown" || !strings.Contains(unknown.NameZh, "未知传送原因") {
		t.Fatalf("unexpected unknown cot mapping: %+v", unknown)
	}
}

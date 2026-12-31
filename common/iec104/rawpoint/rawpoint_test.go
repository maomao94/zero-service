package rawpoint

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"zero-service/common/iec104/util"
	"zero-service/common/tsdbx"
	"zero-service/facade/streamevent/streamevent"
)

// testMsgID 测试用 msgId。
const testMsgID = "0123456789abcdef0123456789abcdef"

const testLinkKey = "link-a"

var testLinkID = util.LinkIDFromKey(testLinkKey)

func validMsg() *streamevent.MsgBody {
	return &streamevent.MsgBody{
		MsgId:       testMsgID,
		Station:     "S1",
		LinkKey:     testLinkKey,
		LinkId:      testLinkID,
		Host:        "10.0.0.1",
		Port:        2404,
		Asdu:        "M_SP_NA_1",
		AsduTypeId:  1,
		PointType:   1,
		Coa:         1,
		Cot:         3,
		BodyRaw:     `{"ioa":100,"value":true,"time":""}`,
		Time:        "2026-12-01 10:00:00.123456",
		MetaDataRaw: `{"stationId":"S1"}`,
	}
}

func schemaByStable(t *testing.T, stable string) tsdbx.Schema {
	t.Helper()
	for _, schema := range Schemas() {
		if schema.Stable == stable {
			return schema
		}
	}
	t.Fatalf("schema %q not found", stable)
	return tsdbx.Schema{}
}

func columnNames(schema tsdbx.Schema) []string {
	names := make([]string, 0, len(schema.Columns))
	for _, col := range schema.Columns {
		names = append(names, col.Name)
	}
	return names
}

func TestSchemasMatchDDL(t *testing.T) {
	schemas := Schemas()
	if len(schemas) != 12 {
		t.Fatalf("got %d schemas, want 12", len(schemas))
	}

	seen := map[string]bool{}
	for _, schema := range schemas {
		if seen[schema.Stable] {
			t.Fatalf("duplicate stable %q", schema.Stable)
		}
		seen[schema.Stable] = true
		if schema.Columns[0].Name != "ts" {
			t.Fatalf("%s: first column must be ts, got %q", schema.Stable, schema.Columns[0].Name)
		}
		if len(schema.Tags) != 6 {
			t.Fatalf("%s: got %d tags, want 6", schema.Stable, len(schema.Tags))
		}
	}

	wantStables := []string{
		StableSinglePoint, StableDoublePoint, StableMeasuredValueScaled, StableMeasuredValueNormal,
		StableStepPosition, StableBitString32, StableMeasuredValueFloat, StableIntegratedTotals,
		StableEventOfProtectionEquipment, StablePackedStartEventsOfProtectionEquipment, StablePackedOutputCircuitInfo,
		StablePackedSinglePointWithSCD,
	}
	for _, stable := range wantStables {
		if !seen[stable] {
			t.Fatalf("stable %q missing", stable)
		}
	}

	wantSingle := []string{
		"ts", "msg_id", "trace_id", "host_v", "port_v", "asdu", "asdu_type_id",
		"point_type", "cot", "body_time", "ioa_value", "qds", "ov", "bl", "sb", "nt", "iv",
		"body_raw", "ext_1", "ext_2", "ext_3", "ext_4", "ext_5",
	}
	got := columnNames(schemaByStable(t, StableSinglePoint))
	if strings.Join(got, ",") != strings.Join(wantSingle, ",") {
		t.Fatalf("single point columns:\n got %v\nwant %v", got, wantSingle)
	}

	wantCounter := []string{
		"ts", "msg_id", "trace_id", "host_v", "port_v", "asdu", "asdu_type_id",
		"point_type", "cot", "body_time", "counter_reading", "seq_number", "has_carry",
		"is_adjusted", "is_invalid", "body_raw",
		"ext_1", "ext_2", "ext_3", "ext_4", "ext_5",
	}
	got = columnNames(schemaByStable(t, StableIntegratedTotals))
	if strings.Join(got, ",") != strings.Join(wantCounter, ",") {
		t.Fatalf("counter columns:\n got %v\nwant %v", got, wantCounter)
	}
}

func TestFromMsgBodyTags(t *testing.T) {
	m := validMsg()
	m.Pm = &streamevent.PointMapping{
		DeviceId:     "device-1",
		DeviceName:   "1号设备",
		BusinessType: "telemetry",
	}
	point, ok := FromMsgBody(m)
	if !ok {
		t.Fatal("expected point")
	}
	if len(point.Tags) != 6 {
		t.Fatalf("got %d tags, want 6", len(point.Tags))
	}
	pointID := util.PointID(testLinkID, 1, 100)
	// COT 现在是数据列，不再是 tag，检查 binding_hash/device/business_type tags
	wantHash := util.BindingHash(pointID, "device-1", "telemetry")
	if point.Tags[3] != wantHash || point.Tags[4] != "device-1" || point.Tags[5] != "telemetry" {
		t.Fatalf("unexpected binding/device tags: %#v, want hash %q", point.Tags[3:], wantHash)
	}

	m.Pm = nil
	point, ok = FromMsgBody(m)
	if !ok {
		t.Fatal("expected point without mapping")
	}
	wantUnassignedHash := util.BindingHash(pointID, util.Unassigned, util.Unassigned)
	if point.Tags[3] != wantUnassignedHash || point.Tags[4] != util.Unassigned || point.Tags[5] != util.Unassigned {
		t.Fatalf("unmapped tags should be hash %q and %q, got %#v", wantUnassignedHash, util.Unassigned, point.Tags[3:])
	}
}

func TestFromMsgBodyRoutesByDataType(t *testing.T) {
	cases := []struct {
		name      string
		typeID    int32
		pointType int32
		asdu      string
		body      string
		stable    string
		prefix    string
		check     func(t *testing.T, values []any)
	}{
		{
			name: "single point", typeID: 1, pointType: 1, asdu: "M_SP_NA_1",
			body:   `{"ioa":100,"value":true,"qds":160,"ov":false,"bl":false,"sb":true,"nt":false,"iv":true,"time":"2026-12-01 09:59:59.000000"}`,
			stable: StableSinglePoint, prefix: PrefixSinglePoint,
			check: func(t *testing.T, v []any) {
				// 现在列顺序：[0-7: commonHead前8个], [8: cot], [9: body_time], [10+: 类型特定字段]
				if v[10] != true || v[11] != int64(160) || v[14] != true || v[16] != true {
					t.Fatalf("unexpected single values %#v", v[10:17])
				}
				if v[9] != "2026-12-01 09:59:59.000000" {
					t.Fatalf("unexpected body_time %#v", v[9])
				}
			},
		},
		{
			name: "double point", typeID: 3, pointType: 2, asdu: "M_DP_NA_1",
			body:   `{"ioa":100,"value":2,"qds":0,"ov":false,"bl":false,"sb":false,"nt":false,"iv":false,"time":""}`,
			stable: StableDoublePoint, prefix: PrefixDoublePoint,
			check: func(t *testing.T, v []any) {
				if v[10] != int64(2) {
					t.Fatalf("unexpected double value %#v", v[10])
				}
			},
		},
		{
			name: "measured scaled", typeID: 11, pointType: 3, asdu: "M_ME_NB_1",
			body:   `{"ioa":100,"value":500,"qds":0,"ov":false,"bl":false,"sb":false,"nt":false,"iv":false,"time":""}`,
			stable: StableMeasuredValueScaled, prefix: PrefixMeasuredValueScaled,
			check: func(t *testing.T, v []any) {
				if v[10] != int64(500) {
					t.Fatalf("unexpected scaled value %#v", v[10])
				}
			},
		},
		{
			name: "measured normal", typeID: 9, pointType: 4, asdu: "M_ME_NA_1",
			body:   `{"ioa":100,"value":16384,"nva":0.5,"qds":0,"ov":false,"bl":false,"sb":false,"nt":false,"iv":false,"time":""}`,
			stable: StableMeasuredValueNormal, prefix: PrefixMeasuredValueNormal,
			check: func(t *testing.T, v []any) {
				if v[10] != int64(16384) {
					t.Fatalf("unexpected normal value %#v", v[10])
				}
			},
		},
		{
			name: "step position", typeID: 5, pointType: 5, asdu: "M_ST_NA_1",
			body:   `{"ioa":100,"value":{"val":63,"hasTransient":true},"qds":0,"ov":false,"bl":false,"sb":false,"nt":false,"iv":false,"time":""}`,
			stable: StableStepPosition, prefix: PrefixStepPosition,
			check: func(t *testing.T, v []any) {
				if v[10] != int64(63) || v[11] != true {
					t.Fatalf("unexpected step values %#v", v[10:12])
				}
			},
		},
		{
			name: "bit string32", typeID: 7, pointType: 6, asdu: "M_BO_NA_1",
			body:   `{"ioa":100,"value":4294967295,"bsi":"11111111111111111111111111111111","qds":0,"ov":false,"bl":false,"sb":false,"nt":false,"iv":false,"time":""}`,
			stable: StableBitString32, prefix: PrefixBitString32,
			check: func(t *testing.T, v []any) {
				if v[10] != int64(4294967295) {
					t.Fatalf("unexpected bitstring value %#v", v[10])
				}
				if v[11] != "11111111111111111111111111111111" {
					t.Fatalf("unexpected bitstring bsi %#v", v[11])
				}
			},
		},
		{
			name: "measured float", typeID: 13, pointType: 7, asdu: "M_ME_NC_1",
			body:   `{"ioa":100,"value":220.5,"qds":0,"ov":false,"bl":false,"sb":false,"nt":false,"iv":false,"time":""}`,
			stable: StableMeasuredValueFloat, prefix: PrefixMeasuredValueFloat,
			check: func(t *testing.T, v []any) {
				if v[10] != 220.5 {
					t.Fatalf("unexpected float value %#v", v[10])
				}
			},
		},
		{
			name: "counter", typeID: 15, pointType: 8, asdu: "M_IT_NA_1",
			body:   `{"ioa":100,"value":{"counterReading":1000,"seqNumber":5,"hasCarry":true,"isAdjusted":false,"isInvalid":false},"time":""}`,
			stable: StableIntegratedTotals, prefix: PrefixIntegratedTotals,
			check: func(t *testing.T, v []any) {
				if v[10] != int64(1000) || v[11] != int64(5) || v[12] != true || v[13] != false || v[14] != false {
					t.Fatalf("unexpected counter values %#v", v[10:15])
				}
			},
		},
		{
			name: "protection event", typeID: 17, pointType: 9, asdu: "M_EP_TA_1",
			body:   `{"ioa":100,"event":1,"qdp":145,"ei":false,"bl":true,"sb":false,"nt":false,"iv":true,"msec":500,"time":"2026-12-01 09:59:59.000000"}`,
			stable: StableEventOfProtectionEquipment, prefix: PrefixEventOfProtectionEquipment,
			check: func(t *testing.T, v []any) {
				if v[10] != int64(1) || v[11] != int64(145) || v[13] != true || v[16] != true || v[17] != int64(500) {
					t.Fatalf("unexpected event values %#v", v[10:18])
				}
			},
		},
		{
			name: "packed start event", typeID: 18, pointType: 10, asdu: "M_EP_TB_1",
			body:   `{"ioa":100,"event":5,"gs":true,"sl1":false,"sl2":true,"sl3":false,"sie":false,"srd":false,"res1":false,"res2":false,"qdp":0,"ei":false,"bl":false,"sb":false,"nt":false,"iv":false,"msec":120,"time":"2026-12-01 09:59:59.000000"}`,
			stable: StablePackedStartEventsOfProtectionEquipment, prefix: PrefixPackedStartEventsOfProtectionEquipment,
			check: func(t *testing.T, v []any) {
				if v[10] != int64(5) || v[11] != true || v[12] != false || v[13] != true ||
					v[14] != false || v[15] != false || v[16] != false || v[17] != false || v[18] != false ||
					v[25] != int64(120) {
					t.Fatalf("unexpected packed start values %#v", v[10:26])
				}
			},
		},
		{
			name: "output circuit", typeID: 19, pointType: 11, asdu: "M_EP_TC_1",
			body:   `{"ioa":100,"oci":10,"gc":false,"cl1":true,"cl2":false,"cl3":true,"res1":false,"res2":false,"res3":false,"res4":false,"qdp":0,"ei":false,"bl":false,"sb":false,"nt":false,"iv":false,"msec":120,"time":"2026-12-01 09:59:59.000000"}`,
			stable: StablePackedOutputCircuitInfo, prefix: PrefixPackedOutputCircuitInfo,
			check: func(t *testing.T, v []any) {
				if v[10] != int64(10) || v[11] != false || v[12] != true || v[13] != false || v[14] != true ||
					v[15] != false || v[16] != false || v[17] != false || v[18] != false || v[25] != int64(120) {
					t.Fatalf("unexpected output circuit values %#v", v[10:26])
				}
			},
		},
		{
			name: "packed single point", typeID: 20, pointType: 12, asdu: "M_PS_NA_1",
			body:   `{"ioa":100,"scd":65295,"st":"1111111100001111","cd":"0000000000000000","qds":0,"ov":false,"bl":false,"sb":false,"nt":false,"iv":false}`,
			stable: StablePackedSinglePointWithSCD, prefix: PrefixPackedSinglePointWithSCD,
			check: func(t *testing.T, v []any) {
				if v[10] != int64(65295) {
					t.Fatalf("unexpected scd value %#v", v[10])
				}
				if v[11] != "1111111100001111" || v[12] != "0000000000000000" {
					t.Fatalf("unexpected st/cd %#v", v[11:13])
				}
				if v[9] != "" {
					t.Fatalf("packed single point should have empty body_time, got %#v", v[9])
				}
			},
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			m := validMsg()
			m.Asdu, m.AsduTypeId, m.PointType, m.BodyRaw = c.asdu, c.typeID, c.pointType, c.body
			point, ok := FromMsgBody(m)
			if !ok {
				t.Fatal("expected point")
			}
			if point.Stable != c.stable {
				t.Fatalf("stable: got %q, want %q", point.Stable, c.stable)
			}
			pointID := util.PointID(testLinkID, 1, 100)
			want := TableName(c.prefix, pointID, util.BindingHash(pointID, util.Unassigned, util.Unassigned))
			if point.Table != want {
				t.Fatalf("table: got %q, want %q", point.Table, want)
			}
			schema := schemaByStable(t, c.stable)
			if len(point.Values) != len(schema.Columns) {
				t.Fatalf("got %d values, want %d", len(point.Values), len(schema.Columns))
			}
			c.check(t, point.Values)
		})
	}
}

func TestFromMsgBodyRejectsControlAndMismatch(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*streamevent.MsgBody)
	}{
		{"control direction", func(m *streamevent.MsgBody) {
			m.Asdu, m.AsduTypeId, m.PointType = "C_SE_NC_1", 50, 18
		}},
		{"point type mismatch", func(m *streamevent.MsgBody) { m.PointType = 2 }},
		{"point type unspecified", func(m *streamevent.MsgBody) { m.PointType = 0 }},
		{"asdu name mismatch", func(m *streamevent.MsgBody) { m.Asdu = "M_DP_NA_1" }},
		{"unknown asdu type", func(m *streamevent.MsgBody) {
			m.Asdu, m.AsduTypeId, m.PointType = "200", 200, 21
		}},
		{"type id out of range", func(m *streamevent.MsgBody) { m.AsduTypeId = 256 }},
		{"type id negative", func(m *streamevent.MsgBody) { m.AsduTypeId = -1 }},
	}
	for _, c := range cases {
		m := validMsg()
		c.mod(m)
		if _, ok := FromMsgBody(m); ok {
			t.Fatalf("%s: expected rejection", c.name)
		}
	}
}

func TestFromMsgBodyRejectsInvalid(t *testing.T) {
	if _, ok := FromMsgBody(nil); ok {
		t.Fatal("nil message should be rejected")
	}
	if _, ok := FromMsgBody(&streamevent.MsgBody{BodyRaw: "not-json"}); ok {
		t.Fatal("invalid body should be rejected")
	}
	if _, ok := FromMsgBody(&streamevent.MsgBody{BodyRaw: `{"value":1}`}); ok {
		t.Fatal("missing ioa should be rejected")
	}
}

func TestValidateRawASDU(t *testing.T) {
	valid := `{"asdu":"M_SP_NA_1","asduTypeId":1,"pointType":1}`
	if err := ValidateRawASDU(valid); err != nil {
		t.Fatalf("valid raw asdu rejected: %v", err)
	}
	cases := []struct {
		name string
		raw  string
	}{
		{"not object", `not-json`},
		{"missing fields", `{"msgId":"m1"}`},
		{"point type mismatch", `{"asdu":"M_SP_NA_1","asduTypeId":1,"pointType":2}`},
		{"point type zero", `{"asdu":"M_SP_NA_1","asduTypeId":1,"pointType":0}`},
		{"control direction", `{"asdu":"C_SC_NA_1","asduTypeId":45,"pointType":13}`},
		{"unknown type", `{"asdu":"200","asduTypeId":200,"pointType":21}`},
		{"asdu name mismatch", `{"asdu":"M_DP_NA_1","asduTypeId":1,"pointType":1}`},
	}
	for _, c := range cases {
		if err := ValidateRawASDU(c.raw); err == nil {
			t.Fatalf("%s: expected rejection for %s", c.name, c.raw)
		}
	}
}

func TestFromMsgBodyBatchCountsIgnored(t *testing.T) {
	valid1 := validMsg()
	valid2 := validMsg()
	valid2.BodyRaw = `{"ioa":2,"value":false}`
	control := validMsg()
	control.Asdu, control.AsduTypeId, control.PointType = "C_SC_NA_1", 45, 13

	points, ignored := FromMsgBodyBatch([]*streamevent.MsgBody{
		valid1,
		{BodyRaw: `not-json`},
		control,
		valid2,
	})
	if len(points) != 2 || ignored != 2 {
		t.Fatalf("got points=%d ignored=%d", len(points), ignored)
	}
}

func TestFromMsgBodyInvalidUTF8HostReason(t *testing.T) {
	// 非法 UTF-8 的 host 会在归一化时膨胀，必须拒绝，且原因里要带原始 host 便于定位。
	m := validMsg()
	m.Host = strings.Repeat("\xff", util.HostIDMaxBytes)

	_, err := fromMsgBody(m)
	if err == nil {
		t.Fatal("invalid utf8 host should be rejected")
	}
	if !strings.Contains(err.Error(), "UTF-8") || !strings.Contains(err.Error(), `\xff`) {
		t.Fatalf("reason should carry UTF-8 detail and original host, got %v", err)
	}
}

func TestFromMsgBodyRequiresStation(t *testing.T) {
	m := validMsg()
	m.Station = ""
	if _, ok := FromMsgBody(m); ok {
		t.Fatal("empty station should be rejected")
	}
}

func TestFromMsgBodyValidatesStationTopicSegment(t *testing.T) {
	for _, station := range []string{"station-001", "站点001", "330KV"} {
		m := validMsg()
		m.Station = station
		if _, ok := FromMsgBody(m); !ok {
			t.Fatalf("station %q should be accepted as a valid topic segment", station)
		}
	}

	for _, station := range []string{"station 001", "station#001", "station/001", "station+001", "station{1}"} {
		m := validMsg()
		m.Station = station
		if _, ok := FromMsgBody(m); ok {
			t.Fatalf("station %q should be rejected as an invalid topic segment", station)
		}
	}

	m := validMsg()
	m.Station = strings.Repeat("s", 65)
	if _, ok := FromMsgBody(m); ok {
		t.Fatal("oversized station should be rejected")
	}
}

func TestFromMsgBodyInvalidDeviceIDFallsBackUnassigned(t *testing.T) {
	m := validMsg()
	m.Pm = &streamevent.PointMapping{DeviceId: "device#1", BusinessType: "telemetry"}
	point, ok := FromMsgBody(m)
	if !ok {
		t.Fatal("expected point")
	}
	if point.Tags[4] != util.Unassigned {
		t.Fatalf("device tag = %q, want %q", point.Tags[4], util.Unassigned)
	}
}

func TestFromMsgBodyRejectsPointIDMismatch(t *testing.T) {
	m := validMsg()
	m.PointId = util.PointID(testLinkID, 1, 999)
	if _, ok := FromMsgBody(m); ok {
		t.Fatal("mismatched pointId should be rejected")
	}
}

func TestFromMsgBodyAcceptsComputedPointID(t *testing.T) {
	m := validMsg()
	m.PointId = util.PointID(testLinkID, 1, 100)
	if _, ok := FromMsgBody(m); !ok {
		t.Fatal("computed pointId should be accepted")
	}
}

func TestTableNameRejectsInvalidInput(t *testing.T) {
	pointID := util.PointID(testLinkID, 1, 100)
	hash := util.BindingHash(pointID, util.Unassigned, util.Unassigned)
	if got := TableName("", pointID, hash); got != "" {
		t.Fatalf("TableName with empty prefix = %q, want empty", got)
	}
	if got := TableName(PrefixSinglePoint, "not-valid", hash); got != "" {
		t.Fatalf("TableName with invalid pointID = %q, want empty", got)
	}
	if got := TableName(PrefixSinglePoint, pointID, "bad"); got != "" {
		t.Fatalf("TableName with invalid binding hash = %q, want empty", got)
	}
	if got, want := TableName(PrefixSinglePoint, pointID, hash), PrefixSinglePoint+"_"+pointID+"_"+hash; got != want {
		t.Fatalf("TableName = %q, want %q", got, want)
	}
}

func TestPointTable(t *testing.T) {
	pointID := util.PointID(testLinkID, 1, 100)
	if pointID == "" {
		t.Fatal("test point id is empty")
	}
	hash := util.BindingHash(pointID, util.Unassigned, util.Unassigned)
	want := PrefixSinglePoint + "_" + pointID + "_" + hash
	if got, ok := PointTable(StableSinglePoint, pointID, hash); !ok || got != want {
		t.Fatalf("PointTable = %q, %v; want %q, true", got, ok, want)
	}
	if _, ok := PointTable("iec_unknown", pointID, hash); ok {
		t.Fatal("unknown stable should be rejected")
	}
	if _, ok := PointTable("not_a_stable", pointID, hash); ok {
		t.Fatal("unknown stable should be rejected")
	}
	if _, ok := PointTable(StableSinglePoint, "bad-point-id", hash); ok {
		t.Fatal("invalid point id should be rejected")
	}
	if _, ok := PointTable(StableSinglePoint, pointID, "bad"); ok {
		t.Fatal("invalid binding hash should be rejected")
	}
}

func TestValueExtractionHandlesStringNumbers(t *testing.T) {
	m := validMsg()
	m.Asdu, m.AsduTypeId, m.PointType = "M_ME_NC_1", 13, 7
	m.BodyRaw = `{"ioa":100,"value":"220.5","qds":"0","iv":"false"}`

	point, ok := FromMsgBody(m)
	if !ok {
		t.Fatal("expected point")
	}
	if point.Values[10] != 220.5 {
		t.Fatalf("string float value: got %#v", point.Values[10])
	}
	if point.Values[11] != int64(0) {
		t.Fatalf("string qds: got %#v", point.Values[11])
	}
	if point.Values[16] != false {
		t.Fatalf("string bool: got %#v", point.Values[16])
	}
}

func TestMissingFieldsBecomeNil(t *testing.T) {
	m := validMsg()
	m.Asdu, m.AsduTypeId, m.PointType = "M_ME_ND_1", 21, 4
	m.BodyRaw = `{"ioa":100,"value":16384}`

	point, ok := FromMsgBody(m)
	if !ok {
		t.Fatal("expected point")
	}
	// qds/ov/bl/sb/nt/iv 缺失时应为 nil，落库渲染为 NULL，而不是 0/false。
	for i := 11; i <= 16; i++ {
		if point.Values[i] != nil {
			t.Fatalf("value[%d]: got %#v, want nil", i, point.Values[i])
		}
	}
}

// TestSchemasMatchSQLFile 直接解析 model/sql/tdengine.sql，校验 Go 侧 schema 的
// 超表名、列顺序、标签顺序与 DDL 完全一致，避免两侧手工维护漂移。
func TestSchemasMatchSQLFile(t *testing.T) {
	raw, err := os.ReadFile("../../../model/sql/tdengine.sql")
	if err != nil {
		t.Fatalf("read ddl: %v", err)
	}

	stableRe := regexp.MustCompile(`(?s)CREATE STABLE IF NOT EXISTS iec104\.(\w+)\s*\((.*?)\)\s*TAGS\s*\((.*?)\)\s*;`)
	matches := stableRe.FindAllStringSubmatch(string(raw), -1)
	if len(matches) != 12 {
		t.Fatalf("got %d stables in ddl, want 12", len(matches))
	}

	type ddlSchema struct {
		columns []string
		tags    []string
	}
	ddl := make(map[string]ddlSchema, len(matches))
	for _, match := range matches {
		stable := match[1]
		var columns []string
		for _, line := range strings.Split(match[2], "\n") {
			if i := strings.Index(line, "--"); i >= 0 {
				line = line[:i]
			}
			line = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(line), ","))
			if line == "" {
				continue
			}
			columns = append(columns, strings.Fields(line)[0])
		}
		var tags []string
		for _, line := range strings.Split(match[3], "\n") {
			if i := strings.Index(line, "--"); i >= 0 {
				line = line[:i]
			}
			line = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(line), ","))
			if line == "" {
				continue
			}
			tags = append(tags, strings.Fields(line)[0])
		}
		ddl[stable] = ddlSchema{columns: columns, tags: tags}
	}

	schemas := Schemas()
	if len(schemas) != len(ddl) {
		t.Fatalf("schema count: got %d, ddl %d", len(schemas), len(ddl))
	}
	for _, schema := range schemas {
		want, ok := ddl[schema.Stable]
		if !ok {
			t.Fatalf("stable %q not found in ddl", schema.Stable)
		}
		got := columnNames(schema)
		if strings.Join(got, ",") != strings.Join(want.columns, ",") {
			t.Fatalf("%s columns mismatch:\n got %v\nddl %v", schema.Stable, got, want.columns)
		}
		gotTags := make([]string, 0, len(schema.Tags))
		for _, tag := range schema.Tags {
			gotTags = append(gotTags, tag.Name)
		}
		if strings.Join(gotTags, ",") != strings.Join(want.tags, ",") {
			t.Fatalf("%s tags mismatch:\n got %v\nddl %v", schema.Stable, gotTags, want.tags)
		}
	}
}

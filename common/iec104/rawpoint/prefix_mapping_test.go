package rawpoint

import (
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"zero-service/common/iec104/asdutype"

	"github.com/wendy512/go-iecp5/asdu"
)

// asduPrefixExpect 一个监视方向 asduTypeId 的完整落库期望：
// asduTypeId -> pointType(asdutype.DataType) -> 超表 -> 子表前缀。
type asduPrefixExpect struct {
	typeID    asdu.TypeID
	pointType asdutype.DataType
	stable    string
	prefix    string
}

// monitoringPrefixExpects 覆盖全部 32 个监视方向 asduTypeId（含 NA/TA/TB 时标变体）。
// 同一 pointType 的变体必须落到同一张超表、同一前缀，避免同一点位历史被拆表。
var monitoringPrefixExpects = []asduPrefixExpect{
	{asdu.M_SP_NA_1, asdutype.SinglePoint, StableSinglePoint, PrefixSinglePoint},
	{asdu.M_SP_TA_1, asdutype.SinglePoint, StableSinglePoint, PrefixSinglePoint},
	{asdu.M_SP_TB_1, asdutype.SinglePoint, StableSinglePoint, PrefixSinglePoint},

	{asdu.M_DP_NA_1, asdutype.DoublePoint, StableDoublePoint, PrefixDoublePoint},
	{asdu.M_DP_TA_1, asdutype.DoublePoint, StableDoublePoint, PrefixDoublePoint},
	{asdu.M_DP_TB_1, asdutype.DoublePoint, StableDoublePoint, PrefixDoublePoint},

	{asdu.M_ME_NB_1, asdutype.MeasuredValueScaled, StableMeasuredValueScaled, PrefixMeasuredValueScaled},
	{asdu.M_ME_TB_1, asdutype.MeasuredValueScaled, StableMeasuredValueScaled, PrefixMeasuredValueScaled},
	{asdu.M_ME_TE_1, asdutype.MeasuredValueScaled, StableMeasuredValueScaled, PrefixMeasuredValueScaled},

	{asdu.M_ME_NA_1, asdutype.MeasuredValueNormal, StableMeasuredValueNormal, PrefixMeasuredValueNormal},
	{asdu.M_ME_TA_1, asdutype.MeasuredValueNormal, StableMeasuredValueNormal, PrefixMeasuredValueNormal},
	{asdu.M_ME_TD_1, asdutype.MeasuredValueNormal, StableMeasuredValueNormal, PrefixMeasuredValueNormal},
	{asdu.M_ME_ND_1, asdutype.MeasuredValueNormal, StableMeasuredValueNormal, PrefixMeasuredValueNormal},

	{asdu.M_ST_NA_1, asdutype.StepPosition, StableStepPosition, PrefixStepPosition},
	{asdu.M_ST_TA_1, asdutype.StepPosition, StableStepPosition, PrefixStepPosition},
	{asdu.M_ST_TB_1, asdutype.StepPosition, StableStepPosition, PrefixStepPosition},

	{asdu.M_BO_NA_1, asdutype.BitString32, StableBitString32, PrefixBitString32},
	{asdu.M_BO_TA_1, asdutype.BitString32, StableBitString32, PrefixBitString32},
	{asdu.M_BO_TB_1, asdutype.BitString32, StableBitString32, PrefixBitString32},

	{asdu.M_ME_NC_1, asdutype.MeasuredValueFloat, StableMeasuredValueFloat, PrefixMeasuredValueFloat},
	{asdu.M_ME_TC_1, asdutype.MeasuredValueFloat, StableMeasuredValueFloat, PrefixMeasuredValueFloat},
	{asdu.M_ME_TF_1, asdutype.MeasuredValueFloat, StableMeasuredValueFloat, PrefixMeasuredValueFloat},

	{asdu.M_IT_NA_1, asdutype.IntegratedTotals, StableIntegratedTotals, PrefixIntegratedTotals},
	{asdu.M_IT_TA_1, asdutype.IntegratedTotals, StableIntegratedTotals, PrefixIntegratedTotals},
	{asdu.M_IT_TB_1, asdutype.IntegratedTotals, StableIntegratedTotals, PrefixIntegratedTotals},

	{asdu.M_EP_TA_1, asdutype.EventOfProtectionEquipment, StableEventOfProtectionEquipment, PrefixEventOfProtectionEquipment},
	{asdu.M_EP_TD_1, asdutype.EventOfProtectionEquipment, StableEventOfProtectionEquipment, PrefixEventOfProtectionEquipment},

	{asdu.M_EP_TB_1, asdutype.PackedStartEventsOfProtectionEquipment, StablePackedStartEventsOfProtectionEquipment, PrefixPackedStartEventsOfProtectionEquipment},
	{asdu.M_EP_TE_1, asdutype.PackedStartEventsOfProtectionEquipment, StablePackedStartEventsOfProtectionEquipment, PrefixPackedStartEventsOfProtectionEquipment},

	{asdu.M_EP_TC_1, asdutype.PackedOutputCircuitInfo, StablePackedOutputCircuitInfo, PrefixPackedOutputCircuitInfo},
	{asdu.M_EP_TF_1, asdutype.PackedOutputCircuitInfo, StablePackedOutputCircuitInfo, PrefixPackedOutputCircuitInfo},

	{asdu.M_PS_NA_1, asdutype.PackedSinglePointWithSCD, StablePackedSinglePointWithSCD, PrefixPackedSinglePointWithSCD},
}

// TestAllMonitoringAsduTypesMapToStableAndPrefix 全量校验 32 个监视方向 asduTypeId：
// 每个类型都必须能由 pointType 推出唯一超表与前缀，并且实际生成的子表名以该前缀开头。
func TestAllMonitoringAsduTypesMapToStableAndPrefix(t *testing.T) {
	if len(monitoringPrefixExpects) != 32 {
		t.Fatalf("monitoring asdu types: got %d, want 32", len(monitoringPrefixExpects))
	}

	seen := make(map[asdu.TypeID]struct{}, len(monitoringPrefixExpects))
	for _, want := range monitoringPrefixExpects {
		want := want
		name := asdutype.GenTypeName(want.typeID)
		if _, dup := seen[want.typeID]; dup {
			t.Fatalf("%s: duplicate asduTypeId %d", name, want.typeID)
		}
		seen[want.typeID] = struct{}{}

		t.Run(name, func(t *testing.T) {
			if got := asdutype.GetDataType(want.typeID); got != want.pointType {
				t.Fatalf("GetDataType(%s) = %d, want %d", name, got, want.pointType)
			}
			if !asdutype.IsMonitoring(want.pointType) {
				t.Fatalf("%s: pointType %d should be monitoring", name, want.pointType)
			}

			// pointType 必须能独立定位到超表，且与 asduTypeId 推导结果一致。
			stable, _, ok := Stable(want.pointType)
			if !ok || stable != want.stable {
				t.Fatalf("Stable(%d) = %q, %v; want %q", want.pointType, stable, ok, want.stable)
			}

			m := validMsg()
			m.Asdu = name
			m.AsduTypeId = int32(want.typeID)
			m.PointType = int32(want.pointType)
			m.BodyRaw = `{"ioa":100}`

			point, ok := FromMsgBody(m)
			if !ok {
				t.Fatalf("%s: FromMsgBody returned no point", name)
			}
			if point.Stable != want.stable {
				t.Fatalf("stable: got %q, want %q", point.Stable, want.stable)
			}
			if got, wantTable := point.Table, want.prefix+"_"+testLinkID+"_1_100"; got != wantTable {
				t.Fatalf("table: got %q, want %q", got, wantTable)
			}
		})
	}
}

// TestMonitoringAsduTypeCoverageIsExhaustive 反向校验 0~255 全类型空间：
// 监视方向 asduTypeId 恰好 32 个，且与期望清单完全一致，不遗漏、不多出。
func TestMonitoringAsduTypeCoverageIsExhaustive(t *testing.T) {
	missing := make(map[asdu.TypeID]struct{}, len(monitoringPrefixExpects))
	for _, c := range monitoringPrefixExpects {
		missing[c.typeID] = struct{}{}
	}

	got := make([]asdu.TypeID, 0, 32)
	for id := 0; id <= 255; id++ {
		typeID := asdu.TypeID(id)
		if asdutype.IsMonitoring(asdutype.GetDataType(typeID)) {
			got = append(got, typeID)
		}
	}
	if len(got) != 32 {
		t.Fatalf("monitoring asdu types: got %d, want 32", len(got))
	}
	for _, typeID := range got {
		if _, ok := missing[typeID]; !ok {
			t.Fatalf("unexpected monitoring asduTypeId %d (%s)", typeID, asdutype.GenTypeName(typeID))
		}
		delete(missing, typeID)
	}
	if len(missing) != 0 {
		names := make([]string, 0, len(missing))
		for typeID := range missing {
			names = append(names, fmt.Sprintf("%d(%s)", typeID, asdutype.GenTypeName(typeID)))
		}
		t.Fatalf("monitoring asduTypeIds missing from expectations: %v", names)
	}
}

// TestStableCommentsMatchASDUTypeIDs 校验每张超表的 comment 精确列出归属它的全部监视方向 ASDU。
// comment 会直接展示在 iecscope 的超表统计/详情中，必须与 asdutype 映射保持同一口径：
// 名称与 typeId 都不能少、不能多、顺序按 typeId 升序。
func TestStableCommentsMatchASDUTypeIDs(t *testing.T) {
	expected := make(map[asdutype.DataType][]string)
	for id := 0; id <= 255; id++ {
		typeID := asdu.TypeID(id)
		dataType := asdutype.GetDataType(typeID)
		if !asdutype.IsMonitoring(dataType) {
			continue
		}
		expected[dataType] = append(expected[dataType], fmt.Sprintf("%s=%d", asdutype.GenTypeName(typeID), id))
	}

	commentASDURe := regexp.MustCompile(`M_[A-Z]{2}_[A-Z0-9]+_[0-9]+=[0-9]+`)
	for _, spec := range specList {
		got := commentASDURe.FindAllString(spec.comment, -1)
		want := expected[spec.dataType]
		if len(got) != len(want) {
			t.Errorf("%s comment %q lists %d ASDU, want %d: %v", spec.stable, spec.comment, len(got), len(want), want)
			continue
		}
		for i := range want {
			if got[i] != want[i] {
				t.Errorf("%s comment %q ASDU[%d] = %q, want %q", spec.stable, spec.comment, i, got[i], want[i])
			}
		}
	}
}

// TestPrefixMappingInvariants 校验落库元数据的结构不变量：
// 13 个超表的 stable/prefix 唯一非空、与常量逐一绑定、前缀符合标识符规则，
// 且每张超表都能被至少一个监视方向 asduTypeId 命中。
func TestPrefixMappingInvariants(t *testing.T) {
	if len(specByDataType) != 12 {
		t.Fatalf("registered stables: got %d, want 12 (plus iec_unknown)", len(specByDataType))
	}

	prefixRe := regexp.MustCompile(`^[a-z][a-z0-9]*$`)
	seenStable := make(map[string]asdutype.DataType, len(specByDataType)+1)
	seenPrefix := make(map[string]asdutype.DataType, len(specByDataType)+1)

	checkSpec := func(spec *tableSpec) {
		t.Helper()
		if spec.stable == "" {
			t.Fatalf("dataType %d: empty stable", spec.dataType)
		}
		if spec.prefix == "" {
			t.Fatalf("%s: empty prefix", spec.stable)
		}
		if !prefixRe.MatchString(spec.prefix) {
			t.Fatalf("%s: prefix %q is not a valid table name segment", spec.stable, spec.prefix)
		}
		if spec.schema.Stable != spec.stable {
			t.Fatalf("dataType %d: schema stable %q, spec stable %q", spec.dataType, spec.schema.Stable, spec.stable)
		}
		if old, dup := seenStable[spec.stable]; dup {
			t.Fatalf("duplicate stable %q for dataType %d and %d", spec.stable, old, spec.dataType)
		}
		seenStable[spec.stable] = spec.dataType
		if old, dup := seenPrefix[spec.prefix]; dup {
			t.Fatalf("duplicate prefix %q for dataType %d and %d (%s)", spec.prefix, old, spec.dataType, spec.stable)
		}
		seenPrefix[spec.prefix] = spec.dataType
	}

	for dataType, spec := range specByDataType {
		if spec.dataType != dataType {
			t.Fatalf("spec key %d != spec.dataType %d", dataType, spec.dataType)
		}
		checkSpec(spec)
	}
	checkSpec(unknownSpec)

	want := map[asdutype.DataType]struct {
		stable string
		prefix string
	}{
		asdutype.SinglePoint:                            {StableSinglePoint, PrefixSinglePoint},
		asdutype.DoublePoint:                            {StableDoublePoint, PrefixDoublePoint},
		asdutype.MeasuredValueScaled:                    {StableMeasuredValueScaled, PrefixMeasuredValueScaled},
		asdutype.MeasuredValueNormal:                    {StableMeasuredValueNormal, PrefixMeasuredValueNormal},
		asdutype.StepPosition:                           {StableStepPosition, PrefixStepPosition},
		asdutype.BitString32:                            {StableBitString32, PrefixBitString32},
		asdutype.MeasuredValueFloat:                     {StableMeasuredValueFloat, PrefixMeasuredValueFloat},
		asdutype.IntegratedTotals:                       {StableIntegratedTotals, PrefixIntegratedTotals},
		asdutype.EventOfProtectionEquipment:             {StableEventOfProtectionEquipment, PrefixEventOfProtectionEquipment},
		asdutype.PackedStartEventsOfProtectionEquipment: {StablePackedStartEventsOfProtectionEquipment, PrefixPackedStartEventsOfProtectionEquipment},
		asdutype.PackedOutputCircuitInfo:                {StablePackedOutputCircuitInfo, PrefixPackedOutputCircuitInfo},
		asdutype.PackedSinglePointWithSCD:               {StablePackedSinglePointWithSCD, PrefixPackedSinglePointWithSCD},
	}
	for dataType, w := range want {
		spec, ok := specByDataType[dataType]
		if !ok {
			t.Fatalf("dataType %d not registered", dataType)
		}
		if spec.stable != w.stable || spec.prefix != w.prefix {
			t.Fatalf("dataType %d: got (%q, %q), want (%q, %q)", dataType, spec.stable, spec.prefix, w.stable, w.prefix)
		}
	}
	if unknownSpec.stable != StableUnknown || unknownSpec.prefix != PrefixUnknown {
		t.Fatalf("unknown spec: got (%q, %q), want (%q, %q)",
			unknownSpec.stable, unknownSpec.prefix, StableUnknown, PrefixUnknown)
	}

	// 可达性：每张落库超表都必须有监视方向 asduTypeId 能推导到，不允许孤儿超表。
	reached := make(map[asdutype.DataType]bool, len(specByDataType))
	for _, c := range monitoringPrefixExpects {
		reached[c.pointType] = true
	}
	for dataType := range specByDataType {
		if !reached[dataType] {
			t.Fatalf("stable %q (dataType %d) is not reachable from any monitoring asduTypeId",
				specByDataType[dataType].stable, dataType)
		}
	}
}

// docPrefixRow docs/iec104/iec104.md 超表映射表中的一行。
type docPrefixRow struct {
	stable    string
	typeIDs   []int
	pointType int
	prefix    string
}

// TestPrefixMappingDocsInSync 校验 docs/iec104/iec104.md 的“原始数据超表”映射表
// 与代码中的 stable / pointType / prefix 完全一致，避免文档与实现各自漂移。
func TestPrefixMappingDocsInSync(t *testing.T) {
	raw, err := os.ReadFile("../../../docs/iec104/iec104.md")
	if err != nil {
		t.Fatalf("read docs: %v", err)
	}
	rows := parsePrefixDocsTable(t, string(raw))
	if len(rows) != 13 {
		t.Fatalf("docs rows: got %d, want 13", len(rows))
	}

	// 代码侧期望：stable -> pointType/prefix，asduTypeId -> 行。
	wantByStable := make(map[string]asduPrefixExpect, len(monitoringPrefixExpects)+1)
	wantByTypeID := make(map[int]asduPrefixExpect, len(monitoringPrefixExpects))
	for _, c := range monitoringPrefixExpects {
		if _, dup := wantByTypeID[int(c.typeID)]; !dup {
			wantByTypeID[int(c.typeID)] = c
		}
		if _, dup := wantByStable[c.stable]; !dup {
			wantByStable[c.stable] = c
		}
	}
	wantByStable[StableUnknown] = asduPrefixExpect{
		pointType: asdutype.UNKNOWN,
		stable:    StableUnknown,
		prefix:    PrefixUnknown,
	}

	docTypeIDs := make(map[int]string, len(monitoringPrefixExpects))
	docStables := make(map[string]bool, len(rows))
	for _, row := range rows {
		if docStables[row.stable] {
			t.Fatalf("docs duplicate stable %q", row.stable)
		}
		docStables[row.stable] = true

		want, ok := wantByStable[row.stable]
		if !ok {
			t.Fatalf("docs stable %q not found in code", row.stable)
		}
		if row.pointType != int(want.pointType) {
			t.Fatalf("%s pointType: docs %d, code %d", row.stable, row.pointType, want.pointType)
		}
		if row.prefix != want.prefix+"_" {
			t.Fatalf("%s prefix: docs %q, code %q_", row.stable, row.prefix, want.prefix)
		}

		if row.stable == StableUnknown {
			if len(row.typeIDs) != 0 {
				t.Fatalf("unknown row should not list numeric asduTypeId, got %v", row.typeIDs)
			}
			continue
		}
		if len(row.typeIDs) == 0 {
			t.Fatalf("%s: no asduTypeId listed", row.stable)
		}
		for _, typeID := range row.typeIDs {
			code, ok := wantByTypeID[typeID]
			if !ok {
				t.Fatalf("%s: docs list asduTypeId %d not monitored in code", row.stable, typeID)
			}
			if code.stable != row.stable {
				t.Fatalf("asduTypeId %d: docs stable %q, code stable %q", typeID, row.stable, code.stable)
			}
			if old, dup := docTypeIDs[typeID]; dup {
				t.Fatalf("asduTypeId %d listed twice: %q and %q", typeID, old, row.stable)
			}
			docTypeIDs[typeID] = row.stable
		}
	}

	if len(docStables) != len(wantByStable) {
		t.Fatalf("docs stables: got %d, want %d", len(docStables), len(wantByStable))
	}
	for stable := range wantByStable {
		if !docStables[stable] {
			t.Fatalf("docs missing stable %q", stable)
		}
	}
	if len(docTypeIDs) != 32 {
		t.Fatalf("docs asduTypeId count: got %d, want 32", len(docTypeIDs))
	}
	for typeID := range wantByTypeID {
		if _, ok := docTypeIDs[typeID]; !ok {
			t.Fatalf("docs missing asduTypeId %d (%s)", typeID, asdutype.GenTypeName(asdu.TypeID(typeID)))
		}
	}
}

func parsePrefixDocsTable(t *testing.T, content string) []docPrefixRow {
	t.Helper()
	lines := strings.Split(content, "\n")
	start := -1
	for i, line := range lines {
		if strings.Contains(line, "| 超表 |") &&
			strings.Contains(line, "覆盖 asduTypeId") &&
			strings.Contains(line, "子表前缀") {
			start = i + 1
			break
		}
	}
	if start < 0 {
		t.Fatal("docs prefix table header not found")
	}

	typeIDRe := regexp.MustCompile(`\d+`)
	var rows []docPrefixRow
	for _, line := range lines[start:] {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "|") {
			break
		}
		cells := strings.Split(line, "|")
		if len(cells) < 6 {
			t.Fatalf("malformed docs table row: %q", line)
		}
		cell := func(i int) string { return strings.TrimSpace(cells[i]) }
		stable := strings.Trim(cell(1), "`")
		if stable == "" || strings.HasPrefix(stable, "---") {
			continue
		}

		pointType, err := strconv.Atoi(cell(3))
		if err != nil {
			t.Fatalf("%s pointType %q: %v", stable, cell(3), err)
		}
		row := docPrefixRow{
			stable:    stable,
			typeIDs:   nil,
			pointType: pointType,
			prefix:    strings.Trim(cell(4), "`"),
		}
		for _, s := range typeIDRe.FindAllString(cell(2), -1) {
			typeID, err := strconv.Atoi(s)
			if err != nil {
				t.Fatalf("%s asduTypeId %q: %v", stable, s, err)
			}
			row.typeIDs = append(row.typeIDs, typeID)
		}
		rows = append(rows, row)
	}
	return rows
}

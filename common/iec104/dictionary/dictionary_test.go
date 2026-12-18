package dictionary

import "testing"

func TestCategories(t *testing.T) {
	categories := Categories()
	if len(categories) < 8 {
		t.Fatalf("Categories() = %d, want at least 8", len(categories))
	}
	seen := map[string]bool{}
	for _, category := range categories {
		if category.Code == "" || category.Name == "" {
			t.Fatalf("empty category: %+v", category)
		}
		if len(category.Items) == 0 {
			t.Fatalf("category %s has no items", category.Code)
		}
		seen[category.Code] = true
	}
	for _, code := range []string{"point_type", "command_type", "asdu_type", "cot", "quality_qds", "quality_qdp", "single_point_state", "double_point_state", "oci_bit", "scd"} {
		if !seen[code] {
			t.Fatalf("missing category %s", code)
		}
	}
}

func TestNames(t *testing.T) {
	if got := PointTypeNameZh(0); got != "未指定" {
		t.Fatalf("PointTypeNameZh(0) = %q", got)
	}
	if got := PointTypeNameZh(1); got != "单点遥信" {
		t.Fatalf("PointTypeNameZh(1) = %q", got)
	}
	if got := ASDUTypeNameZh(13); got != "短浮点测量值" {
		t.Fatalf("ASDUTypeNameZh(13) = %q", got)
	}
}

func TestPointTypeCategoryValues(t *testing.T) {
	var pointType *Category
	for i := range Categories() {
		if Categories()[i].Code == "point_type" {
			pointType = &Categories()[i]
		}
	}
	if pointType == nil {
		t.Fatal("point_type category missing")
	}
	for _, item := range pointType.Items {
		if item.Category != "point_type" {
			t.Fatalf("item %s category = %q", item.Code, item.Category)
		}
		// value 与消息体 pointType 同一套 1 基编号（1~12 监视方向、21 未知兜底；0 保留未指定）。
		if item.Value < 1 || (item.Value > 12 && item.Value != 21) {
			t.Fatalf("item %s value = %d, want business pointType numbering", item.Code, item.Value)
		}
		if item.Code == "POINT_TYPE_SINGLE_POINT" && item.Value != 1 {
			t.Fatalf("POINT_TYPE_SINGLE_POINT value = %d, want 1", item.Value)
		}
		if item.Code == "POINT_TYPE_UNKNOWN" && item.Value != 21 {
			t.Fatalf("POINT_TYPE_UNKNOWN value = %d, want 21", item.Value)
		}
	}
}

func TestAllPointTypeCh(t *testing.T) {
	items := AllPointTypeCh()
	if len(items) != 21 {
		t.Fatalf("AllPointTypeCh() = %d items, want 21 (1~21)", len(items))
	}
	byType := make(map[int]PointTypeCh, len(items))
	monitoring := 0
	for _, item := range items {
		byType[item.PointType] = item
		if item.Monitoring {
			monitoring++
		}
	}
	if monitoring != 12 {
		t.Fatalf("monitoring count = %d, want 12 (1~12)", monitoring)
	}
	if _, ok := byType[0]; ok {
		t.Fatal("pointType 0 should be reserved as unspecified")
	}
	// 单点覆盖 3 种时标变体，且是可查询的监视方向。
	if got := byType[1]; !got.Monitoring || got.AsduTypeCount != 3 || got.Name != "SinglePoint" || got.NameZh != "单点遥信" {
		t.Fatalf("pointType 1 = %+v, want monitoring single point with 3 ASDU variants", got)
	}
	// 累计量同样 3 种时标变体。
	if got := byType[8]; !got.Monitoring || got.AsduTypeCount != 3 {
		t.Fatalf("pointType 8 = %+v, want monitoring counter with 3 ASDU variants", got)
	}
	// 命令与未知兜底不可查询。
	if byType[13].Monitoring || byType[20].Monitoring || byType[21].Monitoring {
		t.Fatal("command/system/unknown pointType should not be monitoring")
	}
}

func TestAllCOT(t *testing.T) {
	items := AllCOT()
	if len(items) == 0 {
		t.Fatal("AllCOT() is empty")
	}
	seen := make(map[int]bool, len(items))
	for _, item := range items {
		if item.Name == "" || item.NameZh == "" {
			t.Fatalf("empty COT: %+v", item)
		}
		if seen[item.Cause] {
			t.Fatalf("duplicate COT cause %d", item.Cause)
		}
		seen[item.Cause] = true
	}
	if got := LookupCOT(3); got.Cause != 3 || got.Name != "Spontaneous" || got.NameZh != "突发/自发" {
		t.Fatalf("LookupCOT(3) = %+v, want Spontaneous", got)
	}
	if got := LookupCOT(9999); got.Cause != 9999 || got.Name != "Unknown" || got.NameZh != "未知传送原因(Unknown)" {
		t.Fatalf("LookupCOT(9999) = %+v, want Unknown fallback", got)
	}
}

func TestCOTCategory(t *testing.T) {
	var cot *Category
	for _, category := range Categories() {
		if category.Code == "cot" {
			item := category
			cot = &item
			break
		}
	}
	if cot == nil {
		t.Fatal("cot category missing")
	}
	all := AllCOT()
	if len(cot.Items) != len(all) {
		t.Fatalf("cot category items = %d, want %d", len(cot.Items), len(all))
	}
	for _, item := range cot.Items {
		if item.Category != "cot" {
			t.Fatalf("item %s category = %q", item.Code, item.Category)
		}
		if item.Code == "" || item.NameZh == "" {
			t.Fatalf("incomplete cot item: %+v", item)
		}
	}
}

func TestAllTypeIDsCopy(t *testing.T) {
	ids := AllTypeIDs()
	if len(ids) == 0 {
		t.Fatal("AllTypeIDs() is empty")
	}
	ids[0] = 0
	if AllTypeIDs()[0] == 0 {
		t.Fatal("AllTypeIDs() returned shared backing array")
	}
}

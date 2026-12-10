package util

import (
	"strings"
	"testing"
)

func TestLinkIDFromKey(t *testing.T) {
	// "a" = 0x61 = 97，base36(97) = "2p"。
	if got, want := LinkIDFromKey("a"), "h2p"; got != want {
		t.Fatalf("LinkIDFromKey(\"a\") = %q, want %q", got, want)
	}
	if !ValidLinkID(LinkIDFromKey("station-a-link-1")) {
		t.Fatal("ValidLinkID rejected a legal link ID")
	}
	if got := LinkIDFromKey(""); got != "" {
		t.Fatalf("LinkIDFromKey(\"\") = %q, want empty", got)
	}
	// 非法字符（中文、斜杠、空格、点号）与超长一律拒绝。
	for _, bad := range []string{"站点", "a/b", "a b", "a.b", strings.Repeat("a", LinkKeyMaxBytes+1)} {
		if got := LinkIDFromKey(bad); got != "" {
			t.Fatalf("LinkIDFromKey(%q) = %q, want empty", bad, got)
		}
	}
}

func TestLinkIDFromKeyStableAcrossHostChange(t *testing.T) {
	// link_id 只由 link_key 决定，host/port 不在入参里，天然不受采集地址变更影响。
	a := LinkIDFromKey("station-a-link-1")
	b := LinkIDFromKey("station-a-link-1")
	if a != b {
		t.Fatalf("LinkIDFromKey unstable: %q vs %q", a, b)
	}
}

func TestLinkIDFromKeyNoCollision(t *testing.T) {
	seen := map[string]string{}
	for _, key := range []string{"a", "A", "a-b", "a_b", "station-a-link-1", "station-a-link-2"} {
		id := LinkIDFromKey(key)
		if other, ok := seen[id]; ok {
			t.Fatalf("LinkIDFromKey collision: %q and %q -> %q", key, other, id)
		}
		seen[id] = key
	}
}

func TestDecodeLinkKeyRoundTrip(t *testing.T) {
	for _, key := range []string{"a", "station-a-link-1", strings.Repeat("a", LinkKeyMaxBytes)} {
		id := LinkIDFromKey(key)
		got, ok := DecodeLinkKey(id)
		if !ok || got != key {
			t.Fatalf("DecodeLinkKey(%q) = (%q, %v), want (%q, true)", id, got, ok, key)
		}
	}
	// 非 link_key 编码产出、非规范写法、非法串全部解码失败。
	for _, id := range []string{"", "h", "h0", "h0abc", "ABC", "h2p0"} {
		if got, ok := DecodeLinkKey(id); ok {
			t.Fatalf("DecodeLinkKey(%q) = (%q, true), want ok=false", id, got)
		}
	}
}

func TestValidLinkKey(t *testing.T) {
	for _, key := range []string{"a", "A", "a-b", "a_b", "station-a-link-1", strings.Repeat("a", LinkKeyMaxBytes)} {
		if !ValidLinkKey(key) {
			t.Fatalf("ValidLinkKey(%q) = false, want true", key)
		}
	}
	for _, key := range []string{"", "站点", "a/b", "a b", "a.b", strings.Repeat("a", LinkKeyMaxBytes+1)} {
		if ValidLinkKey(key) {
			t.Fatalf("ValidLinkKey(%q) = true, want false", key)
		}
	}
}

func TestCanonicalHost(t *testing.T) {
	cases := map[string]string{
		"10.0.0.1":         "10.0.0.1",
		" EXAMPLE.COM. ":   "example.com",
		"[FE80::1]":        "fe80::1",
		"FE80::1":          "fe80::1",
		"sub.example.com.": "sub.example.com",
	}
	for input, want := range cases {
		if got := CanonicalHost(input); got != want {
			t.Fatalf("CanonicalHost(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestPointID(t *testing.T) {
	// 明文十进制：<linkId>_<coa>_<ioa>。
	const linkID = "h1knopqh9tnd48"
	cases := []struct {
		coa  uint32
		ioa  int64
		want string
	}{
		{1, 100, "h1knopqh9tnd48_1_100"},
		{0, 0, "h1knopqh9tnd48_0_0"},
		{65535, 16777215, "h1knopqh9tnd48_65535_16777215"},
	}
	for _, c := range cases {
		if got := PointID(linkID, c.coa, c.ioa); got != c.want {
			t.Fatalf("PointID(%q, %d, %d) = %q, want %q", linkID, c.coa, c.ioa, got, c.want)
		}
	}
	// 越界入参返回空串。
	if got := PointID(linkID, 65536, 0); got != "" {
		t.Fatalf("PointID coa overflow = %q, want empty", got)
	}
	if got := PointID(linkID, 1, -1); got != "" {
		t.Fatalf("PointID ioa negative = %q, want empty", got)
	}
	if got := PointID("", 1, 100); got != "" {
		t.Fatalf("PointID empty linkID = %q, want empty", got)
	}
	if !ValidPointID(PointID(LinkIDFromKey("station-a-link-1"), 1, 1001)) {
		t.Fatal("ValidPointID rejected a legal point ID")
	}
}

func TestPointIDDistinguishesLinkAndAddress(t *testing.T) {
	linkA := LinkIDFromKey("station-a-link-1")
	linkB := LinkIDFromKey("station-a-link-2")
	base := PointID(linkA, 1, 1001)
	cases := map[string]string{
		"different link_key": PointID(linkB, 1, 1001),
		"different coa":      PointID(linkA, 2, 1001),
		"different ioa":      PointID(linkA, 1, 1002),
	}
	for name, got := range cases {
		if got == base {
			t.Fatalf("%s: PointID collision, both %q", name, got)
		}
	}
}

func TestParsePointID(t *testing.T) {
	linkID := LinkIDFromKey("station-a-link-1")
	gotLink, coa, ioa, ok := ParsePointID(PointID(linkID, 1, 1001))
	if !ok || gotLink != linkID || coa != 1 || ioa != 1001 {
		t.Fatalf("ParsePointID = (%q, %d, %d, %v)", gotLink, coa, ioa, ok)
	}
	if _, _, _, ok := ParsePointID("bad"); ok {
		t.Fatal("ParsePointID accepted an invalid id")
	}
}

func TestValidPointID(t *testing.T) {
	linkID := LinkIDFromKey("station-a-link-1")
	valid := []string{
		PointID(linkID, 1, 1001),
		PointID(linkID, 0, 0),
	}
	for _, id := range valid {
		if !ValidPointID(id) {
			t.Fatalf("ValidPointID(%q) = false, want true", id)
		}
	}

	invalid := []string{
		"",
		linkID,
		linkID + "_",
		linkID + "_" + strings.Repeat("z", 20),
		"_" + linkID + "_1_1001",
		linkID + "_-1",
		linkID + "_1_extra",
		"H" + linkID + "_1_1001",
		// 后缀带前导零：能解码成同样的 coa/ioa，但不是生成器产出的规范串。
		linkID + "_0" + PointID(linkID, 1, 1001)[len(linkID)+1:],
	}
	for _, id := range invalid {
		if ValidPointID(id) {
			t.Fatalf("ValidPointID(%q) = true, want false", id)
		}
	}
}

func TestPointIDRejectsInvalidLinkID(t *testing.T) {
	// 非法 linkID 必须返回空串，而不是拼出一个 ValidPointID 不认的 ID。
	for _, linkID := range []string{"", "ABC", "h0", "h0abc", strings.Repeat("h", LinkIDMaxBytes)} {
		if got := PointID(linkID, 1, 1001); got != "" {
			t.Fatalf("PointID(%q, 1, 1001) = %q, want empty", linkID, got)
		}
	}
}

func TestGeneratorMatchesValidator(t *testing.T) {
	// 生成器产出的 ID 必须 100% 通过校验，且校验不接受等价但不同的写法。
	keys := []string{"a", "station-a-link-1", strings.Repeat("a", LinkKeyMaxBytes)}
	for _, key := range keys {
		linkID := LinkIDFromKey(key)
		if !ValidLinkID(linkID) {
			t.Fatalf("ValidLinkID(%q) rejected generated id", linkID)
		}
		for _, coa := range []uint32{0, 1, 65535} {
			for _, ioa := range []int64{0, 1001, 1<<24 - 1} {
				id := PointID(linkID, coa, ioa)
				if !ValidPointID(id) {
					t.Fatalf("ValidPointID(%q) rejected generated id", id)
				}
				if gotLink, gotCoa, gotIoa, ok := ParsePointID(id); !ok || gotLink != linkID || gotCoa != coa || gotIoa != ioa {
					t.Fatalf("ParsePointID(%q) = (%q, %d, %d, %v)", id, gotLink, gotCoa, gotIoa, ok)
				}
			}
		}
	}
}

func TestValidLinkID(t *testing.T) {
	valid := []string{
		LinkIDFromKey("station-a-link-1"),
		LinkIDFromKey("station-a-link-2"),
	}
	for _, id := range valid {
		if !ValidLinkID(id) {
			t.Fatalf("ValidLinkID(%q) = false, want true", id)
		}
	}
	invalid := []string{
		"",
		"_abc",
		"abc_",
		"ABC",
		"hqxff5p92prn5-2404",
		// base36 规范编码不带前导零，以下都是生成器产不出的串。
		"h0",
		"h0abc",
		"h00",
		strings.Repeat("a", LinkIDMaxBytes+1),
	}
	for _, id := range invalid {
		if ValidLinkID(id) {
			t.Fatalf("ValidLinkID(%q) = true, want false", id)
		}
	}
}

func TestValidHost(t *testing.T) {
	if !ValidHost("10.0.0.1") || !ValidHost("fe80::1") || !ValidHost("example.com") {
		t.Fatal("ValidHost rejected a legal host")
	}
	if ValidHost("") || ValidHost(strings.Repeat("a", HostIDMaxBytes+1)) {
		t.Fatal("ValidHost accepted an illegal host")
	}
	if !ValidHost("fe80::1") || !ValidHost("2001:db8::1") {
		t.Fatal("ValidHost rejected a legal IPv6 host")
	}
}

func TestCheckHost(t *testing.T) {
	// 非法 UTF-8：ToLower 会膨胀成 3 倍字节，必须在原串上提前拒绝并给出原因。
	bad := strings.Repeat("\xff", HostIDMaxBytes)
	err := CheckHost(bad)
	if err == nil || !strings.Contains(err.Error(), "UTF-8") {
		t.Fatalf("CheckHost(bad utf8) = %v, want UTF-8 error", err)
	}
	// 原因里必须带原始 host，否则现场无法定位是哪条链路。
	if !strings.Contains(err.Error(), `\xff`) {
		t.Fatalf("CheckHost error should quote the original host, got %v", err)
	}

	if err := CheckHost(""); err == nil || !strings.Contains(err.Error(), "empty") {
		t.Fatalf("CheckHost(empty) = %v, want empty error", err)
	}

	long := strings.Repeat("a", HostIDMaxBytes+1)
	if err := CheckHost(long); err == nil || !strings.Contains(err.Error(), "too long") {
		t.Fatalf("CheckHost(long) = %v, want too-long error", err)
	}

	if err := CheckHost("Example.COM."); err != nil {
		t.Fatalf("CheckHost(legal) = %v, want nil", err)
	}
}

func TestMaxEncodedLengths(t *testing.T) {
	linkKey := strings.Repeat("a", LinkKeyMaxBytes)
	linkID := LinkIDFromKey(linkKey)
	if len(linkID) > LinkIDMaxBytes {
		t.Fatalf("linkID length = %d, want <= %d", len(linkID), LinkIDMaxBytes)
	}

	pointID := PointID(linkID, 65535, 1<<24-1)
	if len(pointID) > PointIDMaxBytes {
		t.Fatalf("pointID length = %d, want <= %d", len(pointID), PointIDMaxBytes)
	}

	table := "stp_" + linkID + "_65535_16777215"
	if len(table) > 192 {
		t.Fatalf("subtable length = %d, want <= 192", len(table))
	}
}

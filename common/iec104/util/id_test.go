package util

import (
	"strings"
	"testing"
)

func TestLinkID(t *testing.T) {
	if got, want := LinkID("10.0.0.1", 2404), "h7gzcl69m2xgqadtno"; got != want {
		t.Fatalf("LinkID = %q, want %q", got, want)
	}
	if got, want := LinkID("sub.example.com", 2404), "h9lniddvmoshfgprwiezv967x31wk"; got != want {
		t.Fatalf("LinkID = %q, want %q", got, want)
	}
	if !ValidLinkID(LinkID("10.0.0.1", 2404)) {
		t.Fatal("ValidLinkID rejected a legal link ID")
	}
}

func TestLinkIDDomainNoCollision(t *testing.T) {
	// 直接替换 . 和 - 时 a-b.com 与 a.b-c.com 会撞成同一个段名。
	if LinkID("a-b.com", 2404) == LinkID("a.b-c.com", 2404) {
		t.Fatal("LinkID collision between different domains")
	}
}

func TestLinkIDCanonicalStability(t *testing.T) {
	base := LinkID("example.com", 2404)
	if LinkID("EXAMPLE.COM.", 2404) != base {
		t.Fatal("LinkID should normalize case and trailing dot")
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
	linkID := LinkID("10.0.0.1", 2404)
	if got, want := PointIDFromHost("10.0.0.1", 2404, 1, 1001), linkID+"_1z142qx"; got != want {
		t.Fatalf("PointIDFromHost = %q, want %q", got, want)
	}
	if got, want := PointID(linkID, 1, 1001), linkID+"_1z142qx"; got != want {
		t.Fatalf("PointID = %q, want %q", got, want)
	}
	if !ValidPointID(PointID(linkID, 1, 1001)) {
		t.Fatal("ValidPointID rejected a legal point ID")
	}
}

func TestPointIDDistinguishesLinkAndAddress(t *testing.T) {
	base := PointIDFromHost("10.0.0.1", 2404, 1, 1001)
	cases := map[string]string{
		"same coa/ioa, different host": PointIDFromHost("10.0.0.2", 2404, 1, 1001),
		"same host, different port":    PointIDFromHost("10.0.0.1", 2405, 1, 1001),
		"same link, different coa":     PointIDFromHost("10.0.0.1", 2404, 2, 1001),
		"same link, different ioa":     PointIDFromHost("10.0.0.1", 2404, 1, 1002),
	}
	for name, got := range cases {
		if got == base {
			t.Fatalf("%s: PointID collision, both %q", name, got)
		}
	}
}

func TestParsePointID(t *testing.T) {
	linkID := LinkID("10.0.0.1", 2404)
	gotLink, coa, ioa, ok := ParsePointID(PointID(linkID, 1, 1001))
	if !ok || gotLink != linkID || coa != 1 || ioa != 1001 {
		t.Fatalf("ParsePointID = (%q, %d, %d, %v)", gotLink, coa, ioa, ok)
	}
	if _, _, _, ok := ParsePointID("bad"); ok {
		t.Fatal("ParsePointID accepted an invalid id")
	}
}

func TestValidPointID(t *testing.T) {
	linkID := LinkID("10.0.0.1", 2404)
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
	hosts := []string{"10.0.0.1", "example.com", strings.Repeat("中", 10)}
	for _, host := range hosts {
		linkID := LinkID(host, 2404)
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
		LinkID("10.0.0.1", 2404),
		LinkID("example.com", 65535),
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
	host := strings.Repeat("a", HostIDMaxBytes)
	linkID := LinkID(host, 65535)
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

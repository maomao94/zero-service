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
	}
	for _, id := range invalid {
		if ValidPointID(id) {
			t.Fatalf("ValidPointID(%q) = true, want false", id)
		}
	}
}

func TestValidLinkID(t *testing.T) {
	valid := []string{
		LinkID("10.0.0.1", 2404),
		"h0",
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

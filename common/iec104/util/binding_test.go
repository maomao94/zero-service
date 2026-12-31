package util

import (
	"strings"
	"testing"
)

func TestBindingHashFixedLengthAndStability(t *testing.T) {
	pointID := PointID(LinkIDFromKey("link-1"), 1, 100)
	if pointID == "" {
		t.Fatal("derive point id failed")
	}
	hash := BindingHash(pointID, "device-1", "alarm")
	if len(hash) != BindingHashLength {
		t.Fatalf("BindingHash length = %d, want %d (hash=%q)", len(hash), BindingHashLength, hash)
	}
	if !ValidBindingHash(hash) {
		t.Fatalf("ValidBindingHash(%q) = false", hash)
	}
	if again := BindingHash(pointID, "device-1", "alarm"); again != hash {
		t.Fatalf("BindingHash not stable: %q != %q", again, hash)
	}
	if trimmed := BindingHash(" "+pointID+" ", " device-1 ", " alarm "); trimmed != hash {
		t.Fatalf("BindingHash not normalized: %q != %q", trimmed, hash)
	}
	unassignedEmpty := BindingHash(pointID, "", "")
	unassignedDefault := BindingHash(pointID, Unassigned, Unassigned)
	if unassignedEmpty != unassignedDefault {
		t.Fatalf("empty assignment hash = %q, want %q", unassignedEmpty, unassignedDefault)
	}
	if !ValidBindingHash(unassignedEmpty) {
		t.Fatalf("ValidBindingHash(%q) = false", unassignedEmpty)
	}
}

func TestBindingHashDistinguishesPointAndBinding(t *testing.T) {
	pointID := PointID(LinkIDFromKey("link-1"), 1, 100)
	otherPointID := PointID(LinkIDFromKey("link-1"), 1, 101)
	candidates := []string{
		BindingHash(pointID, "device-1", "alarm"),
		BindingHash(otherPointID, "device-1", "alarm"),
		BindingHash(pointID, "device-2", "alarm"),
		BindingHash(pointID, "device-1", "normal"),
		BindingHash(pointID, Unassigned, "alarm"),
		BindingHash(pointID, "device-1", Unassigned),
	}
	seen := make(map[string]struct{}, len(candidates))
	for _, item := range candidates {
		if !ValidBindingHash(item) {
			t.Fatalf("invalid binding hash %q", item)
		}
		if _, ok := seen[item]; ok {
			t.Fatalf("duplicate binding hash %q in %v", item, candidates)
		}
		seen[item] = struct{}{}
	}
}

func TestBindingHashInvalidInput(t *testing.T) {
	if got := BindingHash("not-a-point-id", "device-1", "alarm"); got != "" {
		t.Fatalf("invalid point id hash = %q, want empty", got)
	}
	if ValidBindingHash("") || ValidBindingHash("x123") ||
		ValidBindingHash("bnot-base36!") ||
		ValidBindingHash(strings.ToUpper(BindingHash(PointID(LinkIDFromKey("link-1"), 1, 100), "device-1", "alarm"))) {
		t.Fatal("ValidBindingHash accepted invalid input")
	}
}

func TestBindingHashMaxInputWithinColumn(t *testing.T) {
	linkID := "h" + strings.Repeat("1", 47)
	pointID := linkID + "_65535_16777215"
	longDevice := strings.Repeat("d", DeviceIDMaxBytes)
	longBusiness := strings.Repeat("t", BusinessTypeMaxBytes)
	hash := BindingHash(pointID, longDevice, longBusiness)
	if len(hash) != BindingHashLength || len(hash) > BindingHashMaxBytes {
		t.Fatalf("binding hash length = %d, want %d and <= %d", len(hash), BindingHashLength, BindingHashMaxBytes)
	}
	if !ValidBindingHash(hash) {
		t.Fatalf("ValidBindingHash(%q) = false", hash)
	}
}

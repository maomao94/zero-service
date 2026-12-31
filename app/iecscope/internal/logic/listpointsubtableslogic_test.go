package logic

import (
	"testing"

	"zero-service/common/iec104/util"
)

func TestBuildPointSubtableLikePattern(t *testing.T) {
	got := buildPointSubtableLikePattern("h1_1_100")
	want := `%\_h1\_1\_100\_%`
	if got != want {
		t.Fatalf("buildPointSubtableLikePattern = %q, want %q", got, want)
	}
}

func TestBindingHashFromPointSubtableName(t *testing.T) {
	pointID := "h1_1_100"
	hash := util.BindingHash(pointID, util.Unassigned, util.Unassigned)
	table := "sp_" + pointID + "_" + hash
	if got := bindingHashFromPointSubtableName(table); got != hash {
		t.Fatalf("bindingHashFromPointSubtableName = %q, want %q", got, hash)
	}
	if got := bindingHashFromPointSubtableName("sp_h1_1_100_invalid"); got != "" {
		t.Fatalf("invalid suffix resolved to %q, want empty", got)
	}
}

package model

import (
	"context"
	"testing"

	"zero-service/common/iec104/util"
)

func TestUpsertFromClientCreatesAndUpdates(t *testing.T) {
	db := newImportTestDB(t)
	ctx := context.Background()
	store := NewIecLinkStore(db)

	seed := IecLinkSeed{
		Station: "S1",
		LinkKey: "link-1",
		LinkId:  util.LinkIDFromKey("link-1"),
		Host:    "10.0.0.1",
		Port:    2404,
	}
	created, err := store.UpsertFromClient(ctx, seed)
	if err != nil {
		t.Fatalf("UpsertFromClient create: %v", err)
	}
	if created.Host != "10.0.0.1" || created.Port != 2404 || created.Station != "S1" {
		t.Fatalf("created link = %+v", created)
	}

	seed.Host = "10.0.0.2"
	seed.Port = 2405
	updated, err := store.UpsertFromClient(ctx, seed)
	if err != nil {
		t.Fatalf("UpsertFromClient update: %v", err)
	}
	if updated.Host != "10.0.0.2" || updated.Port != 2405 || updated.Id != created.Id {
		t.Fatalf("updated link = %+v, want same id and new host/port", updated)
	}
	var count int64
	if err := db.Model(&IecLink{}).Where("link_id = ?", seed.LinkId).Count(&count).Error; err != nil {
		t.Fatalf("count links: %v", err)
	}
	if count != 1 {
		t.Fatalf("link count = %d, want 1", count)
	}
	got, err := store.FindByLinkID(ctx, seed.LinkId)
	if err != nil {
		t.Fatalf("FindByLinkID: %v", err)
	}
	if got.Host != "10.0.0.2" || got.Port != 2405 {
		t.Fatalf("persisted link = %+v", got)
	}
	for _, key := range []string{"link-2", "link-3"} {
		_, err := store.UpsertFromClient(ctx, IecLinkSeed{
			Station: "S1", LinkKey: key, LinkId: util.LinkIDFromKey(key), Host: "10.0.0.9", Port: 2404,
		})
		if err != nil {
			t.Fatalf("seed %s: %v", key, err)
		}
	}
	countByStation, err := store.CountByStation(ctx, "S1")
	if err != nil {
		t.Fatalf("CountByStation: %v", err)
	}
	if countByStation != 3 {
		t.Fatalf("CountByStation(S1) = %d, want 3", countByStation)
	}
	stations, links, err := store.CountTotals(ctx)
	if err != nil {
		t.Fatalf("CountTotals: %v", err)
	}
	if stations != 1 || links != 3 {
		t.Fatalf("CountTotals = (%d,%d), want (1,3)", stations, links)
	}
	byStation, err := store.CountByStations(ctx, []string{"S1", "S2"})
	if err != nil {
		t.Fatalf("CountByStations: %v", err)
	}
	if byStation["S1"] != 3 || byStation["S2"] != 0 {
		t.Fatalf("CountByStations = %+v, want S1=3 S2=0", byStation)
	}
}

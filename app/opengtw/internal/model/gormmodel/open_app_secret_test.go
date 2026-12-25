package gormmodel

import (
	"database/sql"
	"testing"
	"time"

	"zero-service/common/gormx"
)

func newOpenAppSecretTestDB(t *testing.T) *gormx.DB {
	t.Helper()
	db := gormx.MustOpenWithConf(gormx.Config{
		DataSource:   "file:" + t.Name() + "?mode=memory&cache=shared&parseTime=true&_loc=auto",
		MaxIdleConns: 1,
		MaxOpenConns: 1,
	})
	db.MustAutoMigrate(&OpenAppSecret{})
	return db
}

func TestOpenAppSecretActiveExpireAtIsNull(t *testing.T) {
	db := newOpenAppSecretTestDB(t)
	store := NewOpenAppSecretStore(db)
	secret := &OpenAppSecret{AppId: "app_test", SecretHash: "hash", Status: 1}
	if err := store.Create(t.Context(), secret); err != nil {
		t.Fatalf("create secret: %v", err)
	}

	var got OpenAppSecret
	if err := db.WithContext(t.Context()).First(&got, "id = ?", secret.Id).Error; err != nil {
		t.Fatalf("find secret: %v", err)
	}
	if got.ExpireAt.Valid {
		t.Fatalf("active secret expire_at = %v, want NULL", got.ExpireAt.Time)
	}
}

func TestReplaceOnlyMarksActiveSecretAndPreservesOldExpiry(t *testing.T) {
	db := newOpenAppSecretTestDB(t)
	store := NewOpenAppSecretStore(db)
	now := time.Now()

	if err := store.Create(t.Context(), &OpenAppSecret{AppId: "app_test", SecretHash: "hash_1", Status: 1}); err != nil {
		t.Fatalf("create first secret: %v", err)
	}
	expire1 := now.Add(24 * time.Hour)
	if err := store.Replace(t.Context(), "app_test", "hash_2", "", expire1); err != nil {
		t.Fatalf("first replace: %v", err)
	}
	expire2 := now.Add(48 * time.Hour)
	if err := store.Replace(t.Context(), "app_test", "hash_3", "", expire2); err != nil {
		t.Fatalf("second replace: %v", err)
	}

	var rows []OpenAppSecret
	if err := db.WithContext(t.Context()).Where("app_id = ?", "app_test").Order("created_at ASC, id ASC").Find(&rows).Error; err != nil {
		t.Fatalf("list secrets: %v", err)
	}
	if len(rows) != 3 {
		t.Fatalf("secret rows = %d, want 3", len(rows))
	}
	if rows[0].Status != 2 || !rows[0].ExpireAt.Valid || !rows[0].ExpireAt.Time.Equal(expire1) {
		t.Fatalf("first old secret = status %d expire %v, want status 2 expire %v", rows[0].Status, rows[0].ExpireAt, expire1)
	}
	if rows[1].Status != 2 || !rows[1].ExpireAt.Valid || !rows[1].ExpireAt.Time.Equal(expire2) {
		t.Fatalf("second old secret = status %d expire %v, want status 2 expire %v", rows[1].Status, rows[1].ExpireAt, expire2)
	}
	if rows[2].Status != 1 || rows[2].ExpireAt.Valid {
		t.Fatalf("latest secret = status %d expire %v, want status 1 expire NULL", rows[2].Status, rows[2].ExpireAt)
	}
}

func TestMarkExpiredMarksOnlyExpiredRetainedSecrets(t *testing.T) {
	db := newOpenAppSecretTestDB(t)
	store := NewOpenAppSecretStore(db)
	now := time.Now()

	rows := []OpenAppSecret{
		{AppId: "app_test", SecretHash: "active", Status: 1},
		{AppId: "app_test", SecretHash: "future", Status: 2, ExpireAt: sqlNullTime(now.Add(time.Hour))},
		{AppId: "app_test", SecretHash: "expired", Status: 2, ExpireAt: sqlNullTime(now.Add(-time.Hour))},
	}
	for i := range rows {
		if err := store.Create(t.Context(), &rows[i]); err != nil {
			t.Fatalf("create secret %d: %v", i, err)
		}
	}

	affected, err := store.MarkExpired(t.Context(), now)
	if err != nil {
		t.Fatalf("mark expired: %v", err)
	}
	if affected != 1 {
		t.Fatalf("affected rows = %d, want 1", affected)
	}

	wantStatus := map[string]int{"active": 1, "future": 2, "expired": 3}
	for hash, want := range wantStatus {
		var got OpenAppSecret
		if err := db.WithContext(t.Context()).Where("app_id = ? AND secret_hash = ?", "app_test", hash).First(&got).Error; err != nil {
			t.Fatalf("find %s: %v", hash, err)
		}
		if got.Status != want {
			t.Fatalf("secret %s status = %d, want %d", hash, got.Status, want)
		}
	}
}

func sqlNullTime(v time.Time) sql.NullTime {
	return sql.NullTime{Time: v, Valid: true}
}

package importx

import (
	"context"
	"errors"
	"testing"

	"zero-service/common/gormx"

	"gorm.io/gorm"
)

type testImportRow struct {
	Station    string
	DeviceID   string
	DeviceName string
}

type testImportKey struct {
	Station  string
	DeviceID string
}

type testImportModel struct {
	ID         int64 `gorm:"primaryKey;autoIncrement"`
	Station    string
	DeviceID   string
	DeviceName string
}

func (testImportModel) TableName() string { return "importx_test_model" }

func newImportxTestDB(t *testing.T) *gormx.DB {
	t.Helper()
	db := gormx.MustOpenWithConf(gormx.Config{
		DataSource: "file:" + t.TempDir() + "/importx.db?_loc=auto&parseTime=true",
	})
	if err := db.AutoMigrate(&testImportModel{}); err != nil {
		t.Fatalf("AutoMigrate: %v", err)
	}
	t.Cleanup(func() {
		if sqlDB, err := db.DB.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	return db
}

func testImportKeyOf(row testImportRow) testImportKey {
	return testImportKey{Station: row.Station, DeviceID: row.DeviceID}
}

func testImportPrepare(tx *gorm.DB, rows []testImportRow) (map[testImportKey]struct{}, error) {
	existing := make(map[testImportKey]struct{}, len(rows))
	for _, row := range rows {
		var current testImportModel
		err := tx.Where("station = ? AND device_id = ?", row.Station, row.DeviceID).First(&current).Error
		switch {
		case err == nil:
			existing[testImportKeyOf(row)] = struct{}{}
			if updateErr := tx.Model(&testImportModel{}).Where("id = ?", current.ID).
				Update("device_name", row.DeviceName).Error; updateErr != nil {
				return nil, updateErr
			}
		case errors.Is(err, gorm.ErrRecordNotFound):
			if createErr := tx.Create(&testImportModel{
				Station:    row.Station,
				DeviceID:   row.DeviceID,
				DeviceName: row.DeviceName,
			}).Error; createErr != nil {
				return nil, createErr
			}
		default:
			return nil, err
		}
	}
	return existing, nil
}

func TestStreamCommitsBatchesDeduplicatesAndReportsProgress(t *testing.T) {
	db := newImportxTestDB(t)
	ctx := context.Background()
	if err := db.Create(&testImportModel{Station: "S1", DeviceID: "D1", DeviceName: "old"}).Error; err != nil {
		t.Fatalf("seed model: %v", err)
	}

	var progress []Progress
	source := func(emit func(testImportRow) error, reject func(Issue) error) error {
		if err := emit(testImportRow{Station: "S1", DeviceID: "D1", DeviceName: "updated"}); err != nil {
			return err
		}
		if err := emit(testImportRow{Station: "S1", DeviceID: "D2", DeviceName: "first"}); err != nil {
			return err
		}
		if err := emit(testImportRow{Station: "S1", DeviceID: "D2", DeviceName: "last"}); err != nil {
			return err
		}
		return reject(Issue{RowNumber: 4, Reason: "非法行"})
	}
	stats, err := Stream(ctx, db, source, Options[testImportRow, testImportKey]{
		BatchSize: 2,
		KeyOf:     testImportKeyOf,
		Prepare:   testImportPrepare,
	}, Callbacks{
		OnIssue: func(Issue) error { return nil },
		OnProgress: func(item Progress) {
			progress = append(progress, item)
		},
	})
	if err != nil {
		t.Fatalf("Stream: %v", err)
	}
	want := Progress{Total: 4, Created: 1, Updated: 1, Skipped: 1, Ignored: 1}
	if stats != want {
		t.Fatalf("stats = %+v, want %+v", stats, want)
	}
	if len(progress) != 2 {
		t.Fatalf("progress = %+v, want 2 reports", progress)
	}
	if progress[0] != (Progress{Total: 2, Created: 1, Updated: 1}) {
		t.Fatalf("first progress = %+v", progress[0])
	}
	if progress[1] != want {
		t.Fatalf("second progress = %+v, want %+v", progress[1], want)
	}

	var rows []testImportModel
	if err := db.Order("device_id ASC").Find(&rows).Error; err != nil {
		t.Fatalf("find rows: %v", err)
	}
	if len(rows) != 2 || rows[0].DeviceName != "updated" || rows[1].DeviceName != "last" {
		t.Fatalf("rows = %+v", rows)
	}
}

func TestStreamWrapsSourceErrorAsValidationError(t *testing.T) {
	db := newImportxTestDB(t)
	stats, err := Stream(context.Background(), db, func(_ func(testImportRow) error, _ func(Issue) error) error {
		return errors.New("第 2 行：字段不合法")
	}, Options[testImportRow, testImportKey]{
		KeyOf:   testImportKeyOf,
		Prepare: testImportPrepare,
	}, Callbacks{})
	if err == nil {
		t.Fatal("Stream error = nil")
	}
	var validationErr *ValidationError
	if !errors.As(err, &validationErr) || validationErr.Message != "第 2 行：字段不合法" {
		t.Fatalf("err = %v, want ValidationError", err)
	}
	if stats != (Progress{}) {
		t.Fatalf("stats = %+v, want zero", stats)
	}
}

func TestStreamPropagatesPrepareErrorWithoutWrapping(t *testing.T) {
	db := newImportxTestDB(t)
	sentinel := errors.New("insert failed")
	_, err := Stream(context.Background(), db, SourceFromSlice([]testImportRow{
		{Station: "S1", DeviceID: "D1", DeviceName: "A"},
	}), Options[testImportRow, testImportKey]{
		BatchSize: 1,
		KeyOf:     testImportKeyOf,
		Prepare: func(*gorm.DB, []testImportRow) (map[testImportKey]struct{}, error) {
			return nil, sentinel
		},
	}, Callbacks{})
	if !errors.Is(err, sentinel) {
		t.Fatalf("err = %v, want sentinel", err)
	}
	var validationErr *ValidationError
	if errors.As(err, &validationErr) {
		t.Fatalf("err = %v, should not be ValidationError", err)
	}
}

func TestStreamBeforeCommitErrorKeepsCommittedStats(t *testing.T) {
	db := newImportxTestDB(t)
	sentinel := errors.New("complete error file failed")
	stats, err := Stream(context.Background(), db, SourceFromSlice([]testImportRow{
		{Station: "S1", DeviceID: "D1", DeviceName: "A"},
	}), Options[testImportRow, testImportKey]{
		BatchSize: 1,
		KeyOf:     testImportKeyOf,
		Prepare:   testImportPrepare,
	}, Callbacks{
		OnBeforeCommit: func() error { return sentinel },
	})
	if !errors.Is(err, sentinel) {
		t.Fatalf("err = %v, want sentinel", err)
	}
	if stats != (Progress{Total: 1, Created: 1}) {
		t.Fatalf("stats = %+v, want committed batch stats", stats)
	}
	var count int64
	if err := db.Model(&testImportModel{}).Count(&count).Error; err != nil {
		t.Fatalf("count: %v", err)
	}
	if count != 1 {
		t.Fatalf("count = %d, want 1", count)
	}
}

func TestStreamNilSourceReturnsZeroProgress(t *testing.T) {
	db := newImportxTestDB(t)
	stats, err := Stream(context.Background(), db, nil, Options[testImportRow, testImportKey]{
		KeyOf:   testImportKeyOf,
		Prepare: testImportPrepare,
	}, Callbacks{})
	if err != nil || stats != (Progress{}) {
		t.Fatalf("Stream(nil) = (%+v, %v), want zero/nil", stats, err)
	}
}

package gormx

import "testing"

type stringIDTestModel struct {
	StringIDModel
	Name string `gorm:"column:name"`
}

func (stringIDTestModel) TableName() string { return "string_id_test_models" }

func TestStringIDModelGeneratesUUIDOnCreate(t *testing.T) {
	db := openTestDB(t, &stringIDTestModel{})

	record := stringIDTestModel{Name: "auto"}
	if err := db.Create(&record).Error; err != nil {
		t.Fatalf("create error = %v", err)
	}
	if len(record.Id) != 32 {
		t.Fatalf("id length = %d, want 32: %q", len(record.Id), record.Id)
	}

	explicit := stringIDTestModel{StringIDModel: StringIDModel{Id: "fixed-id"}, Name: "explicit"}
	if err := db.Create(&explicit).Error; err != nil {
		t.Fatalf("create explicit error = %v", err)
	}
	if explicit.Id != "fixed-id" {
		t.Fatalf("explicit id = %q, want fixed-id", explicit.Id)
	}
}

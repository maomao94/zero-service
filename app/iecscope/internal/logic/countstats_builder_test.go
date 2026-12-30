package logic

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"zero-service/common/dbx"
	"zero-service/common/tsdbx"
	"zero-service/model"
)

func TestCountStatsQuerySpec(t *testing.T) {
	tests := []struct {
		name       string
		group      EnergyGroup
		partitions []string
		fragments  []string
	}{
		{
			name:      "none",
			group:     EnergyGroup_ENERGY_GROUP_NONE,
			fragments: []string{"_wstart AS `ts`", "COUNT(*) AS `cnt`"},
		},
		{
			name:       "station",
			group:      EnergyGroup_ENERGY_GROUP_STATION,
			partitions: []string{"tag_station"},
			fragments:  []string{"`tag_station` AS `station_id`"},
		},
		{
			name:       "link",
			group:      EnergyGroup_ENERGY_GROUP_LINK,
			partitions: []string{"tag_station", "tag_link_id"},
			fragments:  []string{"`tag_station` AS `station_id`", "`tag_link_id` AS `link_id`"},
		},
		{
			name:       "point",
			group:      EnergyGroup_ENERGY_GROUP_POINT,
			partitions: []string{"tag_point_id", "tag_station", "tag_link_id"},
			fragments: []string{
				"`tag_point_id` AS `point_id`",
				"`tag_station` AS `station_id`",
				"`tag_link_id` AS `link_id`",
			},
		},
		{
			name:       "device",
			group:      EnergyGroup_ENERGY_GROUP_DEVICE,
			partitions: []string{"tag_station", "tag_device_id"},
			fragments:  []string{"`tag_station` AS `station_id`", "`tag_device_id` AS `device_id`"},
		},
	}

	db := dbx.NewGoqu(string(dbx.DatabaseTypeTAOS), nil)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			spec := buildCountStatsQuerySpec(tt.group)
			if !slices.Equal(spec.partitionCols, tt.partitions) {
				t.Fatalf("partitionCols = %v, want %v", spec.partitionCols, tt.partitions)
			}

			sql, _, err := db.From("measured_float").Select(spec.selects...).ToSQL()
			if err != nil {
				t.Fatalf("render sql: %v", err)
			}
			for _, fragment := range append([]string{"_wstart AS `ts`", "COUNT(*) AS `cnt`"}, tt.fragments...) {
				if !strings.Contains(sql, fragment) {
					t.Fatalf("sql missing %q:\n%s", fragment, sql)
				}
			}
		})
	}
}

func TestApplyPointGroupMeta(t *testing.T) {
	mappings := map[string]model.IecDevicePointMapping{
		"p1": {Station: "S1", LinkId: "h1", DeviceId: "D1", PointName: model.NullableString("开关")},
		"p2": {Station: "S2", LinkId: "h2", DeviceId: "D2", PointName: model.NullableString("温度")},
	}
	// 补零分组：场站、链路、设备与名称全部从映射回填。
	zero := countGroup{pointID: "p1"}
	applyPointGroupMeta(&zero, mappings)
	if zero.stationID != "S1" || zero.linkID != "h1" || zero.deviceID != "D1" || zero.pointName != "开关" {
		t.Fatalf("zero group meta = %+v", zero)
	}

	// 已有数据的点位分组：保留时序标签，名称、设备仅缺省时回填。
	withData := countGroup{stationID: "TS", linkID: "TL", pointID: "p2"}
	applyPointGroupMeta(&withData, mappings)
	if withData.stationID != "TS" || withData.linkID != "TL" || withData.deviceID != "D2" || withData.pointName != "温度" {
		t.Fatalf("data group meta = %+v", withData)
	}

	// 无映射记录：保持原样，不报错。
	unknown := countGroup{pointID: "p3"}
	applyPointGroupMeta(&unknown, mappings)
	if unknown.stationID != "" || unknown.linkID != "" || unknown.deviceID != "" || unknown.pointName != "" {
		t.Fatalf("unknown group meta = %+v", unknown)
	}
}

func TestCountStatsWindowClause(t *testing.T) {
	tests := []struct {
		group       EnergyGroup
		partitionBy string
	}{
		{group: EnergyGroup_ENERGY_GROUP_NONE},
		{group: EnergyGroup_ENERGY_GROUP_STATION, partitionBy: "PARTITION BY tag_station"},
		{group: EnergyGroup_ENERGY_GROUP_LINK, partitionBy: "PARTITION BY tag_station, tag_link_id"},
		{group: EnergyGroup_ENERGY_GROUP_POINT, partitionBy: "PARTITION BY tag_point_id, tag_station, tag_link_id"},
		{group: EnergyGroup_ENERGY_GROUP_DEVICE, partitionBy: "PARTITION BY tag_station, tag_device_id"},
	}
	granularities := []struct {
		granularity TimeGranularity
		want        string
	}{
		{granularity: TimeGranularity_TIME_GRANULARITY_HOUR, want: "INTERVAL(1h)"},
		{granularity: TimeGranularity_TIME_GRANULARITY_DAY, want: tsdbx.DayIntervalClause()},
		{granularity: TimeGranularity_TIME_GRANULARITY_MONTH, want: "INTERVAL(1n)"},
		{granularity: TimeGranularity_TIME_GRANULARITY_YEAR, want: "INTERVAL(1y)"},
	}

	for _, tt := range tests {
		for _, g := range granularities {
			name := fmt.Sprintf("%d/%d", tt.group, g.granularity)
			t.Run(name, func(t *testing.T) {
				spec := buildCountStatsQuerySpec(tt.group)
				got := partitionClause(spec.partitionCols, countIntervalClause(g.granularity))
				want := g.want
				if tt.partitionBy != "" {
					want = tt.partitionBy + " " + g.want
				}
				if got != want {
					t.Fatalf("window clause = %q, want %q", got, want)
				}
			})
		}
	}
}

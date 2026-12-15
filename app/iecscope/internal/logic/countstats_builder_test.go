package logic

import (
	"slices"
	"strings"
	"testing"

	"zero-service/app/iecscope/iecscope"
	"zero-service/common/dbx"
	"zero-service/common/tsdbx"
)

func TestCountStatsQuerySpec(t *testing.T) {
	tests := []struct {
		name       string
		group      iecscope.EnergyGroup
		partitions []string
		fragments  []string
	}{
		{
			name:      "none",
			group:     iecscope.EnergyGroup_ENERGY_GROUP_NONE,
			fragments: []string{"_wstart AS `ts`", "COUNT(*) AS `cnt`"},
		},
		{
			name:       "station",
			group:      iecscope.EnergyGroup_ENERGY_GROUP_STATION,
			partitions: []string{"tag_station"},
			fragments:  []string{"`tag_station` AS `station_id`"},
		},
		{
			name:       "link",
			group:      iecscope.EnergyGroup_ENERGY_GROUP_LINK,
			partitions: []string{"tag_station", "tag_link_id"},
			fragments:  []string{"`tag_station` AS `station_id`", "`tag_link_id` AS `link_id`"},
		},
		{
			name:       "point",
			group:      iecscope.EnergyGroup_ENERGY_GROUP_POINT,
			partitions: []string{"tag_point_id", "tag_station", "tag_link_id"},
			fragments: []string{
				"`tag_point_id` AS `point_id`",
				"`tag_station` AS `station_id`",
				"`tag_link_id` AS `link_id`",
			},
		},
		{
			name:       "device",
			group:      iecscope.EnergyGroup_ENERGY_GROUP_DEVICE,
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

func TestCountStatsWindowClause(t *testing.T) {
	tests := []struct {
		group       iecscope.EnergyGroup
		partitionBy string
	}{
		{group: iecscope.EnergyGroup_ENERGY_GROUP_NONE},
		{group: iecscope.EnergyGroup_ENERGY_GROUP_STATION, partitionBy: "PARTITION BY tag_station"},
		{group: iecscope.EnergyGroup_ENERGY_GROUP_LINK, partitionBy: "PARTITION BY tag_station, tag_link_id"},
		{group: iecscope.EnergyGroup_ENERGY_GROUP_POINT, partitionBy: "PARTITION BY tag_point_id, tag_station, tag_link_id"},
		{group: iecscope.EnergyGroup_ENERGY_GROUP_DEVICE, partitionBy: "PARTITION BY tag_station, tag_device_id"},
	}
	granularities := []struct {
		granularity iecscope.TimeGranularity
		want        string
	}{
		{granularity: iecscope.TimeGranularity_TIME_GRANULARITY_HOUR, want: "INTERVAL(1h)"},
		{granularity: iecscope.TimeGranularity_TIME_GRANULARITY_DAY, want: tsdbx.DayIntervalClause()},
		{granularity: iecscope.TimeGranularity_TIME_GRANULARITY_MONTH, want: "INTERVAL(1n)"},
		{granularity: iecscope.TimeGranularity_TIME_GRANULARITY_YEAR, want: "INTERVAL(1y)"},
	}

	for _, tt := range tests {
		for _, g := range granularities {
			name := tt.group.String() + "/" + g.granularity.String()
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

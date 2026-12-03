package logic

import (
	"sort"
	"time"

	"zero-service/app/iecscope/iecscope"
)

// windowItem 排序分页中间项：key 是稳定的分页键，value 是对外样本。
type windowItem[T any] struct {
	key   string
	value T
}

// paginateWindowItems 在按 key 升序排好的窗口样本上做 keyset 分页。
// items 必须已按 key 升序排序；cursor 是上一页最后一个样本的原始 key。
func paginateWindowItems[T any](items []windowItem[T], cursor, prefix string, pageSize int) ([]T, string) {
	start := 0
	if cursor != "" {
		start = sort.Search(len(items), func(i int) bool { return items[i].key >= cursor })
		if start < len(items) && items[start].key == cursor {
			start++
		}
	}
	end := start + pageSize
	if end > len(items) {
		end = len(items)
	}
	page := items[start:end]
	samples := make([]T, 0, len(page))
	for _, item := range page {
		samples = append(samples, item.value)
	}
	nextPageToken := ""
	if end < len(items) && len(page) > 0 {
		nextPageToken = encodeToken(prefix + page[len(page)-1].key)
	}
	return samples, nextPageToken
}

// energyGroupKey 按分组维度生成分组键与返回字段。
func energyGroupKey(group iecscope.EnergyGroup, stationID, linkID, pointID string) (key, groupedStation, groupedLink, groupedPoint string) {
	switch group {
	case iecscope.EnergyGroup_ENERGY_GROUP_STATION:
		return "s:" + stationID, stationID, "", ""
	case iecscope.EnergyGroup_ENERGY_GROUP_LINK:
		return "l:" + stationID + "\x00" + linkID, stationID, linkID, ""
	case iecscope.EnergyGroup_ENERGY_GROUP_POINT:
		return "p:" + pointID, stationID, linkID, pointID
	default:
		return "all", "", "", ""
	}
}

// energyKey 生成窗口 + 分组结果的分页键。
func energyKey(ts time.Time, stationID, linkID, pointID string) string {
	return formatBucketKey(ts) + "|" + stationID + "|" + linkID + "|" + pointID
}

// formatBucketKey 把窗口起点格式化为稳定键。
func formatBucketKey(ts time.Time) string {
	return ts.UTC().Format("2006-01-02T15:04:05.000000Z")
}

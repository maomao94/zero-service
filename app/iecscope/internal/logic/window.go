package logic

import (
	"sort"
	"time"

	"zero-service/app/iecscope/iecscope"
	"zero-service/common/carbonx"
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
func energyGroupKey(group iecscope.EnergyGroup, stationID, linkID, pointID, deviceID string) (key, groupedStation, groupedLink, groupedPoint, groupedDevice string) {
	switch group {
	case iecscope.EnergyGroup_ENERGY_GROUP_STATION:
		return "s:" + stationID, stationID, "", "", ""
	case iecscope.EnergyGroup_ENERGY_GROUP_LINK:
		return "l:" + stationID + "\x00" + linkID, stationID, linkID, "", ""
	case iecscope.EnergyGroup_ENERGY_GROUP_POINT:
		return "p:" + pointID, stationID, linkID, pointID, ""
	case iecscope.EnergyGroup_ENERGY_GROUP_DEVICE:
		return "d:" + deviceID, stationID, linkID, "", deviceID
	default:
		return "all", "", "", "", ""
	}
}

// energyKey 生成窗口 + 分组结果的分页键。
func energyKey(ts time.Time, stationID, linkID, pointID, deviceID string) string {
	return formatBucketKey(ts) + "|" + stationID + "|" + linkID + "|" + pointID + "|" + deviceID
}

// formatBucketKey 把窗口起点格式化为稳定键。
// 统一走 carbonx 默认时区（Asia/Shanghai），不再强制 UTC。
func formatBucketKey(ts time.Time) string {
	return carbonx.FormatDateTimeMicro(ts)
}

// shanghaiLoc 业务时区，与 carbonx 全局默认时区一致（Asia/Shanghai，无夏令时）。
var shanghaiLoc = func() *time.Location {
	loc, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		// 该时区由 Go 标准库内置，加载失败属于环境异常，直接 panic 暴露。
		panic(err)
	}
	return loc
}()

// countBucketStart 把任意时刻截断到其所属时间桶的起点（Asia/Shanghai 日历）。
//
// 小时/天由 TDengine INTERVAL 直接产出正确桶起点，月/年粒度 TDengine 的
// INTERVAL(1n/1y) 日历边界按服务器时区（UTC）对齐且不支持负 offset，无法对齐上海，
// 因此 SQL 侧统一用天窗口（INTERVAL(1d,16h)）展开，再由本函数按上海日历归并到月/年。
// 本函数既用于归一 TDengine 返回的窗口起点，也用于生成补零所需的完整桶序列。
func countBucketStart(ts time.Time, granularity iecscope.TimeGranularity) time.Time {
	if ts.IsZero() {
		return ts
	}
	lt := ts.In(shanghaiLoc)
	switch granularity {
	case iecscope.TimeGranularity_TIME_GRANULARITY_HOUR:
		return time.Date(lt.Year(), lt.Month(), lt.Day(), lt.Hour(), 0, 0, 0, shanghaiLoc)
	case iecscope.TimeGranularity_TIME_GRANULARITY_DAY:
		return time.Date(lt.Year(), lt.Month(), lt.Day(), 0, 0, 0, 0, shanghaiLoc)
	case iecscope.TimeGranularity_TIME_GRANULARITY_MONTH:
		return time.Date(lt.Year(), lt.Month(), 1, 0, 0, 0, 0, shanghaiLoc)
	case iecscope.TimeGranularity_TIME_GRANULARITY_YEAR:
		return time.Date(lt.Year(), 1, 1, 0, 0, 0, 0, shanghaiLoc)
	default:
		return ts
	}
}

// countBucketNext 返回 ts 所属时间桶的下一个桶起点。
func countBucketNext(ts time.Time, granularity iecscope.TimeGranularity) time.Time {
	lt := ts.In(shanghaiLoc)
	switch granularity {
	case iecscope.TimeGranularity_TIME_GRANULARITY_HOUR:
		return time.Date(lt.Year(), lt.Month(), lt.Day(), lt.Hour()+1, 0, 0, 0, shanghaiLoc)
	case iecscope.TimeGranularity_TIME_GRANULARITY_DAY:
		return time.Date(lt.Year(), lt.Month(), lt.Day()+1, 0, 0, 0, 0, shanghaiLoc)
	case iecscope.TimeGranularity_TIME_GRANULARITY_MONTH:
		return time.Date(lt.Year(), lt.Month()+1, 1, 0, 0, 0, 0, shanghaiLoc)
	case iecscope.TimeGranularity_TIME_GRANULARITY_YEAR:
		return time.Date(lt.Year()+1, 1, 1, 0, 0, 0, 0, shanghaiLoc)
	default:
		return ts
	}
}

// countBuckets 生成 [start, end] 内按粒度对齐的完整时间桶起点序列（含首尾桶）。
// 用于补零：即使某桶无数据也返回 count=0 的样本，让前端能画连续折线。
func countBuckets(start, end time.Time, granularity iecscope.TimeGranularity) []time.Time {
	if start.IsZero() || end.IsZero() || !end.After(start) {
		return nil
	}
	var buckets []time.Time
	cur := countBucketStart(start, granularity)
	stop := countBucketStart(end, granularity)
	for !cur.After(stop) {
		buckets = append(buckets, cur)
		next := countBucketNext(cur, granularity)
		if next.Equal(cur) { // 防御：未知粒度避免死循环
			break
		}
		cur = next
	}
	return buckets
}

// formatBucketLabel 按粒度生成时间桶标签。
// YEAR→"2021"、MONTH→"2021-01"、DAY→"2021-01-01"、HOUR→"2021-01-01 14:00:00"。
func formatBucketLabel(ts time.Time, granularity iecscope.TimeGranularity) string {
	if ts.IsZero() {
		return ""
	}
	lt := ts.In(shanghaiLoc)
	switch granularity {
	case iecscope.TimeGranularity_TIME_GRANULARITY_YEAR:
		return lt.Format("2006")
	case iecscope.TimeGranularity_TIME_GRANULARITY_MONTH:
		return lt.Format("2006-01")
	case iecscope.TimeGranularity_TIME_GRANULARITY_DAY:
		return lt.Format("2006-01-02")
	default: // HOUR 与未知粒度按秒级完整时间戳。
		return lt.Format("2006-01-02 15:04:05")
	}
}

// sortWindowItems 按 key 升序排序窗口样本，供 paginateWindowItems 使用。
func sortWindowItems[T any](items []windowItem[T]) {
	sort.Slice(items, func(i, j int) bool { return items[i].key < items[j].key })
}

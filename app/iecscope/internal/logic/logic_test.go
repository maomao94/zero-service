package logic

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"zero-service/app/iecscope/iecscope"
	"zero-service/app/iecscope/internal/svc"
	"zero-service/common/errx"
	"zero-service/common/iec104/util"
	"zero-service/common/tsdbx"
	"zero-service/third_party/extproto"
)

type fakeReader struct {
	mu      sync.Mutex
	queries []tsdbx.Query
	handler func(q tsdbx.Query) ([]tsdbx.Row, error)
}

func (f *fakeReader) Query(_ context.Context, q tsdbx.Query) ([]tsdbx.Row, error) {
	f.mu.Lock()
	f.queries = append(f.queries, q)
	f.mu.Unlock()
	if f.handler == nil {
		return nil, nil
	}
	return f.handler(q)
}

func (f *fakeReader) Close() error { return nil }

func (f *fakeReader) queryFor(t *testing.T, column string, value any) tsdbx.Query {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, q := range f.queries {
		if filterValue(q.Filters, column) == value {
			return q
		}
	}
	t.Fatalf("no query with %s=%v", column, value)
	return tsdbx.Query{}
}

func (f *fakeReader) lastQuery(t *testing.T) tsdbx.Query {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.queries) == 0 {
		t.Fatal("no query recorded")
	}
	return f.queries[len(f.queries)-1]
}

func measuredPoint(ioa int32) *iecscope.PointSelector {
	return &iecscope.PointSelector{
		Host:      "10.0.0.1",
		Port:      2404,
		Station:   "s1",
		Coa:       1,
		Ioa:       ioa,
		PointType: iecscope.PointType_POINT_TYPE_MEASURED_FLOAT,
	}
}

func filterValue(filters []tsdbx.Filter, column string) any {
	for _, filter := range filters {
		if filter.Column == column {
			return filter.Value
		}
	}
	return nil
}

func TestQueryLatest(t *testing.T) {
	reader := &fakeReader{handler: func(q tsdbx.Query) ([]tsdbx.Row, error) {
		if q.Table == "iec_measured_float" && filterValue(q.Filters, "tag_ioa") == int64(1001) {
			return []tsdbx.Row{{"point_type": int64(6), "ts": time.UnixMicro(1), "ioa_value": float64(1.5)}}, nil
		}
		return nil, nil
	}}
	logic := NewQueryLatestLogic(context.Background(), &svc.ServiceContext{Reader: reader})

	res, err := logic.QueryLatest(&iecscope.QueryLatestReq{Points: []*iecscope.PointSelector{
		measuredPoint(1001),
		measuredPoint(2002),
	}})
	if err != nil {
		t.Fatalf("QueryLatest() error = %v", err)
	}
	if len(res.GetPoints()) != 2 {
		t.Fatalf("len(points) = %d, want 2", len(res.GetPoints()))
	}
	if !res.GetPoints()[0].GetFound() || res.GetPoints()[0].GetRecord() == nil {
		t.Fatal("first point not found")
	}
	if res.GetPoints()[1].GetFound() {
		t.Fatal("second point found = true, want false")
	}
	if res.GetPoints()[0].GetRecord().GetMeasuredFloat().GetValue() != 1.5 {
		t.Fatalf("value = %v, want 1.5", res.GetPoints()[0].GetRecord().GetMeasuredFloat().GetValue())
	}
	query := reader.queryFor(t, "tag_ioa", int64(1001))
	if query.Table != "iec_measured_float" {
		t.Fatalf("table = %q, want super table", query.Table)
	}
	if filterValue(query.Filters, "tag_link_id") != util.LinkID("10.0.0.1", 2404) ||
		filterValue(query.Filters, "tag_station") != "s1" || filterValue(query.Filters, "tag_coa") != int64(1) {
		t.Fatalf("filters = %+v", query.Filters)
	}
}

func TestQuerySeriesPagination(t *testing.T) {
	reader := &fakeReader{handler: func(tsdbx.Query) ([]tsdbx.Row, error) {
		return []tsdbx.Row{
			{"point_type": int64(6), "ts": time.UnixMicro(1), "ioa_value": float64(1)},
			{"point_type": int64(6), "ts": time.UnixMicro(2), "ioa_value": float64(2)},
			{"point_type": int64(6), "ts": time.UnixMicro(3), "ioa_value": float64(3)},
		}, nil
	}}
	logic := NewQuerySeriesLogic(context.Background(), &svc.ServiceContext{Reader: reader})

	res, err := logic.QuerySeries(&iecscope.QuerySeriesReq{
		Point:    measuredPoint(1001),
		PageSize: 2,
	})
	if err != nil {
		t.Fatalf("QuerySeries() error = %v", err)
	}
	if len(res.GetPoints()) != 2 {
		t.Fatalf("len(points) = %d, want 2", len(res.GetPoints()))
	}
	if res.GetNextPageToken() == "" {
		t.Fatal("nextPageToken is empty, want non-empty")
	}
	if q := reader.lastQuery(t); q.Limit != 3 {
		t.Fatalf("query limit = %d, want 3", q.Limit)
	}

	cursor, err := decodePageToken(res.GetNextPageToken())
	if err != nil {
		t.Fatalf("decodePageToken() error = %v", err)
	}
	if cursor != 2 {
		t.Fatalf("cursor = %d, want 2", cursor)
	}

	// 第二页：游标应合并进起始时间。
	if _, err := logic.QuerySeries(&iecscope.QuerySeriesReq{
		Point:     measuredPoint(1001),
		PageSize:  2,
		PageToken: res.GetNextPageToken(),
	}); err != nil {
		t.Fatalf("QuerySeries(page2) error = %v", err)
	}
	if q := reader.lastQuery(t); q.Start != 3 {
		t.Fatalf("page2 start = %d, want 3", q.Start)
	}
}

func TestQuerySeriesDescendingPagination(t *testing.T) {
	reader := &fakeReader{handler: func(tsdbx.Query) ([]tsdbx.Row, error) {
		return []tsdbx.Row{
			{"point_type": int64(6), "ts": time.UnixMicro(10), "ioa_value": float64(10)},
			{"point_type": int64(6), "ts": time.UnixMicro(9), "ioa_value": float64(9)},
		}, nil
	}}
	logic := NewQuerySeriesLogic(context.Background(), &svc.ServiceContext{Reader: reader})

	res, err := logic.QuerySeries(&iecscope.QuerySeriesReq{
		Point:    measuredPoint(1001),
		PageSize: 1,
		Desc:     true,
	})
	if err != nil {
		t.Fatalf("QuerySeries() error = %v", err)
	}
	if res.GetNextPageToken() == "" {
		t.Fatal("nextPageToken is empty, want non-empty")
	}

	if _, err := logic.QuerySeries(&iecscope.QuerySeriesReq{
		Point:     measuredPoint(1001),
		PageSize:  1,
		Desc:      true,
		PageToken: res.GetNextPageToken(),
	}); err != nil {
		t.Fatalf("QuerySeries(page2) error = %v", err)
	}
	if q := reader.lastQuery(t); q.End != 9 {
		t.Fatalf("page2 end = %d, want 9", q.End)
	}
}

func TestQuerySeriesAggregate(t *testing.T) {
	reader := &fakeReader{handler: func(tsdbx.Query) ([]tsdbx.Row, error) {
		return []tsdbx.Row{{"point_type": int64(6), "ts": time.UnixMicro(60000000), "agg_value": float64(9)}}, nil
	}}
	logic := NewQuerySeriesLogic(context.Background(), &svc.ServiceContext{Reader: reader})

	res, err := logic.QuerySeries(&iecscope.QuerySeriesReq{
		Point:     measuredPoint(1001),
		StartTime: 1700000000000000,
		EndTime:   1700000060000000,
		Downsample: &iecscope.Downsample{
			Interval: 60000000,
			Func:     iecscope.AggregateFunc_AGG_FUNC_MAX,
		},
	})
	if err != nil {
		t.Fatalf("QuerySeries() error = %v", err)
	}
	query := reader.lastQuery(t)
	if query.Agg == nil {
		t.Fatal("aggregate is nil")
	}
	if query.Agg.Func != tsdbx.AggMax || query.Agg.Interval != 60000000 || query.Agg.ValueColumn != "ioa_value" {
		t.Fatalf("aggregate = %+v", query.Agg)
	}
	if res.GetPoints()[0].GetValue() != 9 {
		t.Fatalf("value = %v, want 9", res.GetPoints()[0].GetValue())
	}
	if res.GetPoints()[0].GetValueType() != iecscope.PointValueType_POINT_VALUE_TYPE_FLOAT {
		t.Fatalf("valueType = %v, want FLOAT", res.GetPoints()[0].GetValueType())
	}
}

func TestQueryRecordsPagination(t *testing.T) {
	reader := &fakeReader{handler: func(tsdbx.Query) ([]tsdbx.Row, error) {
		return []tsdbx.Row{
			{"point_type": int64(6), "ts": time.UnixMicro(1), "ioa_value": float64(1)},
			{"point_type": int64(6), "ts": time.UnixMicro(2), "ioa_value": float64(2)},
		}, nil
	}}
	logic := NewQueryRecordsLogic(context.Background(), &svc.ServiceContext{Reader: reader})

	res, err := logic.QueryRecords(&iecscope.QueryRecordsReq{
		Point:    measuredPoint(1001),
		PageSize: 1,
	})
	if err != nil {
		t.Fatalf("QueryRecords() error = %v", err)
	}
	if len(res.GetRecords()) != 1 || res.GetNextPageToken() == "" {
		t.Fatalf("records/nextPageToken = %d/%q", len(res.GetRecords()), res.GetNextPageToken())
	}
}

func TestValidationErrorsUseExtprotoCode(t *testing.T) {
	latest := NewQueryLatestLogic(context.Background(), &svc.ServiceContext{Reader: &fakeReader{}})
	if _, err := latest.QueryLatest(&iecscope.QueryLatestReq{}); !errx.IsErrorByPbCode(err, extproto.Code__1_00_PARAM_MISSING) {
		t.Fatalf("empty points error = %v, want PARAM_MISSING", err)
	}

	series := NewQuerySeriesLogic(context.Background(), &svc.ServiceContext{Reader: &fakeReader{}})
	if _, err := series.QuerySeries(&iecscope.QuerySeriesReq{
		Point:     measuredPoint(1001),
		PageToken: "not-a-token",
	}); !errx.IsErrorByPbCode(err, extproto.Code__1_00_PAGINATION_INVALID) {
		t.Fatalf("bad token error = %v, want PAGINATION_INVALID", err)
	}
	if _, err := series.QuerySeries(&iecscope.QuerySeriesReq{
		Point:      measuredPoint(1001),
		Downsample: &iecscope.Downsample{Interval: 1000},
	}); !errx.IsErrorByPbCode(err, extproto.Code__1_00_PARAM_MISSING) {
		t.Fatalf("missing time range error = %v, want PARAM_MISSING", err)
	}

	records := NewQueryRecordsLogic(context.Background(), &svc.ServiceContext{Reader: &fakeReader{}})
	if _, err := records.QueryRecords(&iecscope.QueryRecordsReq{
		Point: &iecscope.PointSelector{Station: "s1", Coa: 1, Ioa: 1},
	}); !errx.IsErrorByPbCode(err, extproto.Code__1_00_PARAM_MISSING) {
		t.Fatalf("unspecified point type error = %v, want PARAM_MISSING", err)
	}
	if _, err := records.QueryRecords(&iecscope.QueryRecordsReq{
		Point: &iecscope.PointSelector{Host: strings.Repeat("a", 65), Port: 2404, Coa: 1, Ioa: 1, PointType: iecscope.PointType_POINT_TYPE_SINGLE_POINT},
	}); !errx.IsErrorByPbCode(err, extproto.Code__1_00_PARAM_INVALID) {
		t.Fatalf("invalid station error = %v, want PARAM_INVALID", err)
	}
}

func TestQuerySeriesRejectsOversizedPage(t *testing.T) {
	logic := NewQuerySeriesLogic(context.Background(), &svc.ServiceContext{Reader: &fakeReader{}})
	_, err := logic.QuerySeries(&iecscope.QuerySeriesReq{
		Point:    measuredPoint(1001),
		PageSize: maxSeriesPageSize + 1,
	})
	if !errx.IsErrorByPbCode(err, extproto.Code__1_00_PARAM_RANGE) {
		t.Fatalf("error = %v, want PARAM_RANGE", err)
	}
}

func TestQueryLatestByPointID(t *testing.T) {
	reader := &fakeReader{handler: func(tsdbx.Query) ([]tsdbx.Row, error) {
		return []tsdbx.Row{{"point_type": int64(6), "ts": time.UnixMicro(1), "ioa_value": float64(1.5)}}, nil
	}}
	logic := NewQueryLatestLogic(context.Background(), &svc.ServiceContext{Reader: reader})

	res, err := logic.QueryLatest(&iecscope.QueryLatestReq{Points: []*iecscope.PointSelector{
		{
			PointId:   util.PointIDFromHost("10.0.0.1", 2404, 1, 1001),
			PointType: iecscope.PointType_POINT_TYPE_MEASURED_FLOAT,
			Station:   "s1",
		},
	}})
	if err != nil {
		t.Fatalf("QueryLatest() error = %v", err)
	}
	if len(res.GetPoints()) != 1 || !res.GetPoints()[0].GetFound() {
		t.Fatal("point should be found")
	}
	query := reader.lastQuery(t)
	if filterValue(query.Filters, "tag_point_id") != util.PointIDFromHost("10.0.0.1", 2404, 1, 1001) {
		t.Fatalf("filters = %+v", query.Filters)
	}
	if filterValue(query.Filters, "tag_link_id") != nil {
		t.Fatalf("pointId query should not filter tag_link_id: %+v", query.Filters)
	}
}

package logic

import (
	"encoding/json"
	"strings"
	"time"

	"zero-service/app/iecscope/iecscope"
	"zero-service/common/dbx"
	"zero-service/common/errx"
	"zero-service/common/tsdbx"
	"zero-service/third_party/extproto"
)

const (
	// defaultStorageListPageSize 运维列表接口（当前查询 / 接入应用）默认分页大小。
	defaultStorageListPageSize = 100
	// maxStorageListPageSize 运维列表接口单页最大条数。
	maxStorageListPageSize = 500
	// defaultTsmaStreamPageSize TSMA / 流式计算元数据列表默认分页大小。
	defaultTsmaStreamPageSize = 10
)

// runningQueryCursor 当前正在执行的 SQL/操作列表 keyset 游标。
//
// 排序键固定为 (create_time ASC, query_id ASC)：create_time 不可变且同一时刻等价于
// 已执行时长从长到短，避免 exec_usec 持续增长导致游标跨页漂移。
type runningQueryCursor struct {
	// CreateTime 上一页最后一条查询的创建时间（微秒精度）。
	CreateTime time.Time
	// QueryID 上一页最后一条查询的 query_id，用于同一创建时间下的唯一兜底排序。
	QueryID string
}

// runningQueryCursorWire 游标 JSON 载体，时间以 Unix 微秒保存。
type runningQueryCursorWire struct {
	CreateTimeMicro int64  `json:"ct"`
	QueryID         string `json:"qid"`
}

// encodeRunningQueryCursor 编码当前正在执行的 SQL/操作列表游标；时间零值或 query_id 为空时返回错误。
func encodeRunningQueryCursor(createTime time.Time, queryID string) (string, error) {
	if createTime.IsZero() || !isNumericID(queryID) {
		return "", errx.NewErrorByPbCode(extproto.Code__1_00_PAGINATION_INVALID, "pageToken 不合法")
	}
	raw, err := json.Marshal(runningQueryCursorWire{
		CreateTimeMicro: createTime.UnixMicro(),
		QueryID:         queryID,
	})
	if err != nil {
		return "", err
	}
	return dbx.EncodePrefixedCursor("rq:", string(raw)), nil
}

// decodeRunningQueryCursor 解析当前正在执行的 SQL/操作列表游标；空 token 返回零值游标表示第一页。
func decodeRunningQueryCursor(token string) (runningQueryCursor, error) {
	raw, err := dbx.DecodePrefixedCursor(strings.TrimSpace(token), "rq:")
	if err != nil {
		return runningQueryCursor{}, errx.NewErrorByPbCode(extproto.Code__1_00_PAGINATION_INVALID, "pageToken 不合法")
	}
	if raw == "" {
		return runningQueryCursor{}, nil
	}
	var wire runningQueryCursorWire
	if err := json.Unmarshal([]byte(raw), &wire); err != nil {
		return runningQueryCursor{}, errx.NewErrorByPbCode(extproto.Code__1_00_PAGINATION_INVALID, "pageToken 不合法")
	}
	if wire.CreateTimeMicro <= 0 || !isNumericID(wire.QueryID) {
		return runningQueryCursor{}, errx.NewErrorByPbCode(extproto.Code__1_00_PAGINATION_INVALID, "pageToken 不合法")
	}
	return runningQueryCursor{
		CreateTime: time.UnixMicro(wire.CreateTimeMicro),
		QueryID:    wire.QueryID,
	}, nil
}

// isNumericID 校验十进制无符号整数 ID，避免非法游标进入 SQL 条件。
func isNumericID(value string) bool {
	if value == "" {
		return false
	}
	for _, ch := range value {
		if ch < '0' || ch > '9' {
			return false
		}
	}
	return true
}

// buildStorageCluster 把 tsdbx 集群状态映射为 proto。
func buildStorageCluster(status *tsdbx.ClusterStatus) *iecscope.StorageCluster {
	cluster := &iecscope.StorageCluster{}
	if status == nil {
		return cluster
	}
	if info := status.Cluster; info != nil {
		cluster.ClusterId = info.ID
		cluster.ClusterName = info.Name
		cluster.ClusterVersion = info.Version
		cluster.UptimeSeconds = info.UptimeSeconds
		cluster.CreateTime = formatSecondTime(info.CreateTime)
		cluster.ExpireTime = formatSecondTime(info.ExpireTime)
	}
	cluster.Dnodes = make([]*iecscope.StorageDnode, 0, len(status.Dnodes))
	for _, node := range status.Dnodes {
		cluster.Dnodes = append(cluster.Dnodes, &iecscope.StorageDnode{
			Id:            node.ID,
			Endpoint:      node.Endpoint,
			Status:        node.Status,
			Vnodes:        node.Vnodes,
			SupportVnodes: node.SupportVnodes,
			CreateTime:    formatSecondTime(node.CreateTime),
			RebootTime:    formatSecondTime(node.RebootTime),
			Note:          node.Note,
		})
	}
	cluster.Mnodes = make([]*iecscope.StorageMnode, 0, len(status.Mnodes))
	for _, node := range status.Mnodes {
		mnode := &iecscope.StorageMnode{
			Id:         node.ID,
			Endpoint:   node.Endpoint,
			Role:       node.Role,
			Status:     node.Status,
			CreateTime: formatSecondTime(node.CreateTime),
			RoleTime:   formatSecondTime(node.RoleTime),
		}
		cluster.Mnodes = append(cluster.Mnodes, mnode)
		if strings.EqualFold(mnode.GetRole(), "leader") {
			cluster.MasterMnodeEndpoint = mnode.GetEndpoint()
			cluster.MasterRoleTime = mnode.GetRoleTime()
		}
	}
	return cluster
}

// buildStorageVGroups 把 tsdbx VGroup 列表映射为 proto。
func buildStorageVGroups(items []tsdbx.VGroupInfo) []*iecscope.StorageVGroup {
	vgroups := make([]*iecscope.StorageVGroup, 0, len(items))
	for _, item := range items {
		vgroups = append(vgroups, &iecscope.StorageVGroup{
			VgroupId:    item.VGroupID,
			TableCount:  item.TableCount,
			Ready:       item.Ready,
			VnodeCount:  item.VnodeCount,
			LeaderDnode: item.LeaderDnode,
		})
	}
	return vgroups
}

// buildStorageIngest 汇总全部应用的原始写入累计计数与耗时。
func buildStorageIngest(rows []tsdbx.AppStat) *iecscope.StorageIngest {
	ingest := &iecscope.StorageIngest{AppCount: int32(len(rows))}
	var insertTime time.Duration
	for _, row := range rows {
		ingest.InsertRequestCount += row.InsertReq
		ingest.InsertRowCount += row.InsertRow
		ingest.InsertBytes += row.InsertBytes
		insertTime += row.InsertTime
	}
	ingest.InsertTimeMs = insertTime.Milliseconds()
	return ingest
}

// buildStorageQuery 汇总全部应用的原始查询累计计数与耗时（不含连接与运行查询）。
func buildStorageQuery(rows []tsdbx.AppStat) *iecscope.StorageQuery {
	query := &iecscope.StorageQuery{}
	var queryTime time.Duration
	for _, row := range rows {
		// 保留 total_req - insert_req 的带符号差值：perf_apps 两个累计字段起点可能不一致，
		// 累计值可为负；固定差值在调用方窗口差分时抵消，可准确得到窗口内非 INSERT 请求增量。
		query.TotalRequestCount += row.TotalReq
		query.QueryRequestCount += row.TotalReq - row.InsertReq
		query.FetchBytes += row.FetchBytes
		queryTime += row.QueryTime
		query.SlowQueryCount += row.SlowQuery
		query.CurrentRequestCount += row.CurrentReq
	}
	query.QueryTimeMs = queryTime.Milliseconds()
	return query
}

// buildStorageApps 将应用统计行转为 proto 原始累计明细。
func buildStorageApps(rows []tsdbx.AppStat) []*iecscope.StorageApp {
	apps := make([]*iecscope.StorageApp, 0, len(rows))
	for _, row := range rows {
		apps = append(apps, buildStorageApp(row))
	}
	return apps
}

// buildStorageApp 把单个应用统计转为 proto 明细，只返回 perf_apps 原始累计字段。
func buildStorageApp(row tsdbx.AppStat) *iecscope.StorageApp {
	queryReq := row.QueryRequestCount()
	return &iecscope.StorageApp{
		AppId:               row.AppID,
		Ip:                  row.IP,
		Pid:                 row.PID,
		Name:                row.Name,
		StartTime:           formatSecondTime(row.StartTime),
		LastAccess:          formatSecondTime(row.LastAccess),
		InsertRequestCount:  row.InsertReq,
		InsertRowCount:      row.InsertRow,
		InsertBytes:         row.InsertBytes,
		InsertTimeMs:        row.InsertTime.Milliseconds(),
		TotalRequestCount:   row.TotalReq,
		QueryRequestCount:   queryReq,
		QueryTimeMs:         row.QueryTime.Milliseconds(),
		FetchBytes:          row.FetchBytes,
		SlowQueryCount:      row.SlowQuery,
		CurrentRequestCount: row.CurrentReq,
	}
}

// buildStorageRunningQuery 把当前正在执行的 SQL/操作映射为 proto。
func buildStorageRunningQuery(row tsdbx.RunningQuery) *iecscope.StorageRunningQuery {
	return &iecscope.StorageRunningQuery{
		QueryId:     row.QueryID,
		KillId:      row.KillID,
		ConnId:      row.ConnID,
		App:         row.App,
		Pid:         row.PID,
		User:        row.User,
		EndPoint:    row.EndPoint,
		CreateTime:  formatSecondTime(row.CreateTime),
		ExecMs:      durationMs(row.ExecTime),
		StableQuery: row.StableQuery,
		SubQuery:    row.SubQuery,
		Sql:         row.SQL,
		UserApp:     row.UserApp,
		UserIp:      row.UserIP,
		PhaseState:  row.PhaseState,
	}
}

// durationMs 把 Duration 转为毫秒浮点数，保留亚毫秒精度。
func durationMs(value time.Duration) float64 {
	return float64(value) / float64(time.Millisecond)
}

package logic

import (
	"encoding/base64"
	"strconv"
	"strings"

	"zero-service/common/errx"
	"zero-service/third_party/extproto"
)

// 各接口的分页与批量上限，避免单次查询拖垮时序库。
const (
	// maxLatestPoints 最新值批量查询的点位上限。
	maxLatestPoints = 200
	// defaultSeriesPageSize / maxSeriesPageSize 序列查询每页点数默认值与上限。
	defaultSeriesPageSize = 2000
	maxSeriesPageSize     = 10000
	// defaultRecordsPageSize / maxRecordsPageSize 原始记录每页条数默认值与上限。
	defaultRecordsPageSize = 100
	maxRecordsPageSize     = 1000
	// queryConcurrency 最新值批量查询的并发度。
	queryConcurrency = 8
)

// 分页 token 采用 Google AIP-158 的不透明游标约定：
//   - 调用方只负责原样回传，不依赖内部结构；
//   - 服务端可在不破坏契约的前提下把单时间戳换成复合游标（时间 + 主键）；
//   - base64 只做封装，不提供防篡改能力，需要防篡改时应追加签名。

// encodePageToken 把时间游标编码为分页 token。
func encodePageToken(ts int64) string {
	return base64.RawURLEncoding.EncodeToString([]byte(strconv.FormatInt(ts, 10)))
}

// decodePageToken 解析分页 token，空 token 返回 0。
func decodePageToken(token string) (int64, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return 0, nil
	}

	raw, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil {
		return 0, errx.NewErrorByPbCode(extproto.Code__1_00_PAGINATION_INVALID, "pageToken 不合法")
	}
	ts, err := strconv.ParseInt(string(raw), 10, 64)
	if err != nil || ts <= 0 {
		return 0, errx.NewErrorByPbCode(extproto.Code__1_00_PAGINATION_INVALID, "pageToken 不合法")
	}
	return ts, nil
}

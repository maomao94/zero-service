package logic

import (
	"context"
	"strings"

	"zero-service/app/iecscope/iecscope"
	"zero-service/app/iecscope/internal/svc"
	"zero-service/common/errx"
	"zero-service/common/iec104/util"
	"zero-service/third_party/extproto"

	"github.com/zeromicro/go-zero/core/logx"
)

// ListLinksLogic 装置目录查询。
type ListLinksLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewListLinksLogic 创建装置目录查询。
func NewListLinksLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListLinksLogic {
	return &ListLinksLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListLinks 从关系库点位映射表聚合装置（链路）下的点位数。
//
// 目录是元数据口径，不再查询时序库，也不返回活跃点位/数据量/首末时间：
// 这些指标依赖 TDengine 全表扫描，在大量子表场景下开销不可控，已从目录接口移除。
func (l *ListLinksLogic) ListLinks(in *iecscope.ListLinksReq) (*iecscope.ListLinksRes, error) {
	if l.svcCtx.DevicePointMappingStore == nil {
		return nil, errx.NewErrorByPbCode(extproto.Code__1_00_BIZ, "关系库未配置，装置目录不可用")
	}
	station := strings.TrimSpace(in.GetStationId())
	if station != "" && !validStation(station) {
		return nil, paramInvalid("stationId 不合法")
	}
	linkKey := strings.TrimSpace(in.GetLinkKey())
	if linkKey != "" && !util.ValidLinkKey(linkKey) {
		return nil, paramInvalid("linkKey 不合法")
	}
	stats, err := l.svcCtx.DevicePointMappingStore.ListLinkStats(l.ctx, station, linkKey)
	if err != nil {
		return nil, errx.NewErrorByPbCodeWrap(extproto.Code__1_00_DB, err, "查询装置目录失败")
	}
	items := make([]*iecscope.LinkItem, 0, len(stats))
	for _, s := range stats {
		items = append(items, &iecscope.LinkItem{
			LinkKey:    s.LinkKey,
			StationId:  s.StationId,
			PointCount: s.PointCount,
			LinkId:     s.LinkId,
		})
	}
	// 装置目录是整体聚合结果，一次性返回全部装置，不做分页。
	return &iecscope.ListLinksRes{Items: items}, nil
}

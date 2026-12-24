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

// ListLinksLogic 链路目录查询。
type ListLinksLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewListLinksLogic 创建链路目录查询。
func NewListLinksLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListLinksLogic {
	return &ListLinksLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListLinks 从关系库链路表分页获取链路目录，点位数实时聚合点位映射表。
//
// 目录是元数据口径，不再查询时序库，也不返回活跃点位/数据量/首末时间：
// 这些指标依赖 TDengine 全表扫描，在大量子表场景下开销不可控，已从目录接口移除。
func (l *ListLinksLogic) ListLinks(in *iecscope.ListLinksReq) (*iecscope.ListLinksRes, error) {
	station := strings.TrimSpace(in.GetStationId())
	if station != "" && !validStation(station) {
		return nil, paramInvalid("stationId 不合法")
	}
	linkKey := strings.TrimSpace(in.GetLinkKey())
	if linkKey != "" && !util.ValidLinkKey(linkKey) {
		return nil, paramInvalid("linkKey 不合法")
	}
	pageNum, pageSize, err := normalizePage(in.GetPageNum(), in.GetPageSize(), 50, 200)
	if err != nil {
		return nil, err
	}
	links, total, err := l.svcCtx.IecLinkStore.List(l.ctx, station, linkKey, pageNum, pageSize)
	if err != nil {
		return nil, errx.NewErrorByPbCodeWrap(extproto.Code__1_00_DB, err, "查询链路目录失败")
	}
	pointCountByLink := make(map[string]int64, len(links))
	if len(links) > 0 {
		linkIDs := make([]string, 0, len(links))
		for i := range links {
			linkIDs = append(linkIDs, links[i].LinkId)
		}
		pointCountRows, err := l.svcCtx.DevicePointMappingStore.ListLinkPointCounts(l.ctx, linkIDs)
		if err != nil {
			return nil, errx.NewErrorByPbCodeWrap(extproto.Code__1_00_DB, err, "查询链路点位数失败")
		}
		for _, count := range pointCountRows {
			pointCountByLink[count.LinkId] = count.PointCount
		}
	}
	items := make([]*iecscope.LinkItem, 0, len(links))
	for i := range links {
		link := &links[i]
		items = append(items, &iecscope.LinkItem{
			LinkKey:    link.LinkKey,
			StationId:  link.Station,
			PointCount: pointCountByLink[link.LinkId],
			LinkId:     link.LinkId,
			Host:       link.Host,
			Port:       int32(link.Port),
		})
	}
	return &iecscope.ListLinksRes{
		Items: items,
		Total: total,
	}, nil
}

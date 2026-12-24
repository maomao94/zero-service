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

// GetLinkDetailLogic 链路详情查询。
type GetLinkDetailLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewGetLinkDetailLogic 创建链路详情查询。
func NewGetLinkDetailLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetLinkDetailLogic {
	return &GetLinkDetailLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// GetLinkDetail 返回单站点内指定链路的点位、设备、业务类型绑定计数（关系库元数据口径）。
// station_id 必填且 link_key / link_id 至少传一个，查询范围始终收敛在单个链路内。
func (l *GetLinkDetailLogic) GetLinkDetail(in *iecscope.GetLinkDetailReq) (*iecscope.GetLinkDetailRes, error) {
	station := strings.TrimSpace(in.GetStationId())
	if station == "" {
		return nil, paramInvalid("stationId 不能为空")
	}
	if !validStation(station) {
		return nil, paramInvalid("stationId 不合法")
	}
	linkKey := strings.TrimSpace(in.GetLinkKey())
	linkID := strings.TrimSpace(in.GetLinkId())
	if linkKey == "" && linkID == "" {
		return nil, paramInvalid("linkKey 与 linkId 不能同时为空")
	}
	if linkKey != "" && !util.ValidLinkKey(linkKey) {
		return nil, paramInvalid("linkKey 不合法")
	}
	if linkID != "" && !util.ValidLinkID(linkID) {
		return nil, paramInvalid("linkId 不合法")
	}

	stat, err := l.svcCtx.DevicePointMappingStore.GetLinkBindingStat(l.ctx, station, linkKey, linkID)
	if err != nil {
		return nil, errx.NewErrorByPbCodeWrap(extproto.Code__1_00_DB, err, "查询链路绑定统计失败")
	}
	if stat.LinkKey == "" {
		stat.LinkKey = linkKey
	}
	if stat.LinkId == "" {
		if linkID != "" {
			stat.LinkId = linkID
		} else if linkKey != "" {
			stat.LinkId = util.LinkIDFromKey(linkKey)
		}
	}

	return &iecscope.GetLinkDetailRes{
		StationId:                     station,
		LinkKey:                       stat.LinkKey,
		LinkId:                        stat.LinkId,
		Host:                          stat.Host,
		Port:                          int32(stat.Port),
		PointCount:                    stat.PointCount,
		BoundPointCount:               stat.BoundPointCount,
		UnboundPointCount:             stat.UnboundPointCount,
		DeviceCount:                   stat.BoundDeviceCount,
		BusinessTypeBoundPointCount:   stat.BusinessTypeBoundPointCount,
		BusinessTypeUnboundPointCount: stat.BusinessTypeUnboundPointCount,
	}, nil
}

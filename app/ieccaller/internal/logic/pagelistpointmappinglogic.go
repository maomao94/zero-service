package logic

import (
	"context"

	"zero-service/app/ieccaller/ieccaller"
	"zero-service/app/ieccaller/internal/svc"
	"zero-service/common/errx"
	"zero-service/common/iec104/asdutype"
	"zero-service/model"
	"zero-service/third_party/extproto"

	"github.com/zeromicro/go-zero/core/logx"
)

type PageListPointMappingLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewPageListPointMappingLogic(ctx context.Context, svcCtx *svc.ServiceContext) *PageListPointMappingLogic {
	return &PageListPointMappingLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// 分页查询点位绑定列表
func (l *PageListPointMappingLogic) PageListPointMapping(in *ieccaller.PageListPointMappingReq) (*ieccaller.PageListPointMappingRes, error) {
	pageNum := in.GetPageNum()
	if pageNum <= 0 {
		pageNum = 1
	}
	pageSize := in.GetPageSize()
	if pageSize <= 0 {
		pageSize = 50
	}
	if pageSize > 200 {
		pageSize = 200
	}
	pointTypes, err := normalizePointTypes(in.GetPointTypes())
	if err != nil {
		return nil, err
	}
	mappings, total, err := l.svcCtx.DevicePointMappingStore.FindPage(l.ctx, model.DevicePointMappingFilter{
		Station:      in.Station,
		LinkId:       in.LinkId,
		Host:         in.Host,
		Port:         in.Port,
		PointId:      in.PointId,
		Coa:          in.Coa,
		DeviceId:     in.DeviceId,
		BusinessType: in.BusinessType,
		DeptCode:     in.DeptCode,
		PointTypes:   pointTypes,
	}, pageNum, pageSize)
	if err != nil {
		return nil, errx.NewErrorByPbCodeWrap(extproto.Code__1_00_DB, err, "分页查询点位映射失败")
	}
	pbMappings := make([]*ieccaller.PbDevicePointMapping, 0, len(mappings))
	for i := range mappings {
		pbMappings = append(pbMappings, toPbDevicePointMapping(&mappings[i]))
	}
	return &ieccaller.PageListPointMappingRes{
		Mappings: pbMappings,
		Total:    total,
		PageNum:  pageNum,
		PageSize: pageSize,
	}, nil
}

// normalizePointTypes 校验点位类型多选参数，去重后返回映射表 point_type 过滤值。
func normalizePointTypes(values []int32) ([]int, error) {
	const maxPointTypes = 20
	if len(values) > maxPointTypes {
		return nil, errx.NewErrorByPbCode(extproto.Code__1_00_PARAM_INVALID, "pointTypes 最多 20 个")
	}
	seen := make(map[int]struct{}, len(values))
	out := make([]int, 0, len(values))
	for _, value := range values {
		pointType := int(value)
		dataType := asdutype.DataType(pointType)
		if !asdutype.IsMonitoring(dataType) && dataType != asdutype.UNKNOWN {
			return nil, errx.NewErrorByPbCode(extproto.Code__1_00_PARAM_INVALID, "pointTypes 包含不支持的类别")
		}
		if _, ok := seen[pointType]; ok {
			continue
		}
		seen[pointType] = struct{}{}
		out = append(out, pointType)
	}
	return out, nil
}

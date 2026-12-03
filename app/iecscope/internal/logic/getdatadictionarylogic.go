package logic

import (
	"context"

	"zero-service/app/iecscope/iecscope"
	"zero-service/app/iecscope/internal/svc"
	"zero-service/common/iec104/dictionary"

	"github.com/zeromicro/go-zero/core/logx"
)

// GetDataDictionaryLogic 业务数据字典查询。
type GetDataDictionaryLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewGetDataDictionaryLogic 创建业务数据字典查询。
func NewGetDataDictionaryLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetDataDictionaryLogic {
	return &GetDataDictionaryLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// GetDataDictionary 返回点位类型、ASDU 类型、品质、状态、命令等固定枚举。
func (l *GetDataDictionaryLogic) GetDataDictionary(in *iecscope.GetDataDictionaryReq) (*iecscope.GetDataDictionaryRes, error) {
	filter := make(map[string]struct{}, len(in.GetCategoryCodes()))
	for _, code := range in.GetCategoryCodes() {
		filter[code] = struct{}{}
	}

	all := dictionary.Categories()
	categories := make([]*iecscope.DictionaryCategory, 0, len(all))
	for _, category := range all {
		if len(filter) > 0 {
			if _, ok := filter[category.Code]; !ok {
				continue
			}
		}
		items := make([]*iecscope.DictionaryItem, 0, len(category.Items))
		for _, item := range category.Items {
			items = append(items, &iecscope.DictionaryItem{
				Code:        item.Code,
				Name:        item.Name,
				NameZh:      item.NameZh,
				Description: item.Description,
				Value:       int32(item.Value),
				Parent:      item.Parent,
			})
		}
		categories = append(categories, &iecscope.DictionaryCategory{
			Code:  category.Code,
			Name:  category.Name,
			Items: items,
		})
	}
	return &iecscope.GetDataDictionaryRes{
		Categories: categories,
	}, nil
}

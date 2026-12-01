package logic

import (
	"context"
	"zero-service/app/bridgemodbus/bridgemodbus"
	"zero-service/app/bridgemodbus/internal/model/gormmodel"
	"zero-service/app/bridgemodbus/internal/svc"
	"zero-service/common/copierx"
	"zero-service/common/errx"
	"zero-service/third_party/extproto"

	"github.com/jinzhu/copier"
	"github.com/pkg/errors"
	"github.com/zeromicro/go-zero/core/logx"
	"gorm.io/gorm"
)

type GetConfigByCodeLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewGetConfigByCodeLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetConfigByCodeLogic {
	return &GetConfigByCodeLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// 根据编码查询详情
func (l *GetConfigByCodeLogic) GetConfigByCode(in *bridgemodbus.GetConfigByCodeReq) (*bridgemodbus.GetConfigByCodeRes, error) {
	if err := validateConfigText("modbusCode", in.GetModbusCode(), 128); err != nil {
		return nil, err
	}
	var cfg gormmodel.ModbusSlaveConfig
	err := l.svcCtx.DB.WithContext(l.ctx).Where("modbus_code = ?", in.ModbusCode).First(&cfg).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errx.NewErrorByPbCode(extproto.Code__1_00_RECORD_NOT_EXIST)
		}
		return nil, errx.NewErrorByPbCode(extproto.Code__1_00_DB, "查询配置失败")
	}
	var pbCfg bridgemodbus.PbModbusConfig
	_ = copier.CopyWithOption(&pbCfg, cfg, copierx.Option)
	return &bridgemodbus.GetConfigByCodeRes{
		Cfg: &pbCfg,
	}, nil
}

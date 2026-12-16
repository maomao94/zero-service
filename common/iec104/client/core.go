package client

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
	"zero-service/common/iec104"
	"zero-service/common/iec104/util"

	"github.com/spf13/cast"
	"github.com/wendy512/go-iecp5/asdu"
	"github.com/wendy512/go-iecp5/cs104"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stat"
)

type ClientConfig struct {
	Host string
	Port int
	// Station 业务站点标识，必填；同一站点可以对应多条从站链路。
	Station string
	// LinkKey 链路业务键，用户手动配置，作为链路稳定身份锚点；
	// host/port 变更时保持不变，link_id 由它可逆编码生成，避免采集地址漂移导致历史数据断裂。
	LinkKey string
	// LinkID 链路技术标识，由 NewClient 根据 LinkKey 计算，不读取配置文件。
	LinkID            string         `json:"-"`
	AutoConnect       bool           `json:",default=true"`
	ReconnectInterval time.Duration  `json:",default=1m"`
	LogEnable         bool           `json:",default=true"`
	MetaData          map[string]any `json:",optional"`
	// TimeZone 从站报文时标时区，默认 Asia/Shanghai；带时标 ASDU 按该时区解析。
	TimeZone string `json:",default=Asia/Shanghai"`
}

// DefaultTimeZone 默认的 IEC104 从站时标时区。
const DefaultTimeZone = "Asia/Shanghai"

func normalizeTimeZone(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return DefaultTimeZone
	}
	return value
}

// Location 返回 TimeZone 对应的时区；未配置时回落到 Asia/Shanghai。
func (cfg ClientConfig) Location() (*time.Location, error) {
	name := normalizeTimeZone(cfg.TimeZone)
	loc, err := time.LoadLocation(name)
	if err != nil {
		return nil, fmt.Errorf("invalid timeZone %q: %w", name, err)
	}
	return loc, nil
}

// Validate 验证配置
func (cfg ClientConfig) Validate() error {
	if cfg.Host == "" {
		return fmt.Errorf("host is required")
	}
	if err := util.CheckHost(cfg.Host); err != nil {
		return fmt.Errorf("invalid host: %w", err)
	}
	if cfg.Port <= 0 || cfg.Port > 65535 {
		return fmt.Errorf("invalid port: %d", cfg.Port)
	}
	if cfg.Station == "" {
		return fmt.Errorf("station is required")
	}
	if len(cfg.Station) > util.StationMaxBytes {
		return fmt.Errorf("station is too long: %d bytes", len(cfg.Station))
	}
	if !util.ValidLinkKey(cfg.LinkKey) {
		return fmt.Errorf("invalid linkKey %q: must be 1-%d bytes of [A-Za-z0-9_-]", cfg.LinkKey, util.LinkKeyMaxBytes)
	}
	if _, err := cfg.Location(); err != nil {
		return err
	}
	return nil
}

// ConnectionEvent 连接事件类型
type ConnectionEvent int

const (
	EventConnected ConnectionEvent = iota
	EventDisconnected
	EventServerActive
)

// Client 104客户端
type Client struct {
	client104    *cs104.Client
	cfg          ClientConfig
	asduCall     ASDUCall
	asduFactory  func(ClientConfig) ASDUCall
	running      atomic.Bool
	handler      *ClientHandler
	cmdReplyPool *CommandReplyPool
}

// ClientOption 客户端选项
type ClientOption func(*Client)

type CommandOption func(*commandOptions)

type commandOptions struct {
	awaitAck bool
}

func WithAck() CommandOption {
	return func(o *commandOptions) {
		o.awaitAck = true
	}
}

// WithASDUHandler 设置ASDU处理器工厂。
// 工厂在 NewClient 完成配置归一化（补齐 LinkID）后调用，处理器能拿到最终配置。
func WithASDUHandler(factory func(ClientConfig) ASDUCall) ClientOption {
	return func(c *Client) {
		c.asduFactory = factory
	}
}

// WithMetaData 设置元数据
func WithMetaData(metaData map[string]any) ClientOption {
	return func(c *Client) {
		c.cfg.MetaData = metaData
	}
}

// WithAutoConnect 设置自动重连
func WithAutoConnect(autoConnect bool) ClientOption {
	return func(c *Client) {
		c.cfg.AutoConnect = autoConnect
	}
}

func MustNewClient(cfg ClientConfig, opts ...ClientOption) *Client {
	cli, err := NewClient(cfg, opts...)
	logx.Must(err)
	return cli
}

// NewClient 创建新的104客户端
func NewClient(cfg ClientConfig, opts ...ClientOption) (*Client, error) {
	cfg.TimeZone = normalizeTimeZone(cfg.TimeZone)
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	cfg.LinkID = util.LinkIDFromKey(cfg.LinkKey)
	if !util.ValidLinkID(cfg.LinkID) {
		return nil, fmt.Errorf("invalid linkId derived from linkKey %q: %s", cfg.LinkKey, cfg.LinkID)
	}

	cmdReplyTTL := 10 * time.Second
	client := &Client{
		cfg:      cfg,
		asduCall: &emptyASDUCall{},
	}

	client.cmdReplyPool = NewCommandReplyPool(cfg.Host, cfg.Port, cmdReplyTTL)

	// 应用选项
	for _, opt := range opts {
		opt(client)
	}
	if client.asduFactory != nil {
		client.asduCall = client.asduFactory(cfg)
	}

	// 初始化客户端处理器
	client.handler = &ClientHandler{
		call:    client.asduCall,
		metrics: stat.NewMetrics(fmt.Sprintf("tcp-%s_%d", cfg.Host, cfg.Port)),
		traceOpts: iec104.FrameTraceOptions{
			Host:    cfg.Host,
			Port:    cfg.Port,
			Station: cfg.Station,
			LinkID:  cfg.LinkID,
		},
	}

	// 初始化104客户端
	client104, err := client.initClient104()
	if err != nil {
		return nil, err
	}
	client.client104 = client104

	return client, nil
}

// initClient104 初始化104客户端
func (c *Client) initClient104() (*cs104.Client, error) {
	opts, err := newClientOption(c.cfg)
	if err != nil {
		return nil, err
	}
	client104 := cs104.NewClient(c.handler, opts)

	// 设置日志配置
	client104.LogMode(c.cfg.LogEnable)
	ctx := logx.ContextWithFields(context.Background(), logx.Field("host", c.cfg.Host), logx.Field("port", c.cfg.Port))
	client104.SetLogProvider(iec104.NewLogProvider(ctx))

	// 设置连接事件处理器
	// running 表示“数据传输已激活”而非“TCP 已连接”：
	// TCP 建立后只发起 START_DT 握手，收到 START_DT_CONFIRM 后才置 running，
	// 避免握手窗口内被下游误认为可以下发命令。
	client104.SetOnConnectHandler(func(_ *cs104.Client) {
		c.running.Store(false)
		// 发送START_DT帧，建立数据传输
		client104.SendStartDt()
		c.onConnectionEvent(EventConnected)
	})

	client104.SetConnectionLostHandler(func(_ *cs104.Client) {
		c.running.Store(false)
		c.onConnectionEvent(EventDisconnected)
	})

	client104.SetServerActiveHandler(func(cli *cs104.Client) {
		// 库在收到 START_DT_CONFIRM 后置 isActive=active 并异步回调本处理器；
		// 若回调时链路已断开则忽略，避免旧连接的确认把 running 提前置位。
		if cli.IsConnected() {
			c.running.Store(true)
		}
		c.onConnectionEvent(EventServerActive)
	})

	return client104, nil
}

func (c *Client) Start() {
	if err := c.Connect(); err != nil {
		logx.Errorw("iec104 client start failed: "+err.Error(), logx.Field("host", c.cfg.Host), logx.Field("port", c.cfg.Port))
	}
}

func (c *Client) Stop() {
	c.running.Store(false)
	c.Close()
}

// Connect 连接到104服务器
func (c *Client) Connect() error {
	return c.client104.Start()
}

// Close 关闭客户端连接
func (c *Client) Close() error {
	c.cmdReplyPool.Close()
	// 仅在线路仍连接时发送 STOP_DT，断链后投递的 U 帧不会被发送出去
	if c.IsConnected() {
		c.client104.SendStopDt()
	}
	return c.client104.Close()
}

// IsConnected 检查客户端是否连接
func (c *Client) IsConnected() bool {
	return c.client104.IsConnected()
}

// IsRunning 检查数据传输是否已激活（已收到 START_DT_CONFIRM 且链路仍连接）。
// 库断链时先置连接状态为断开、随后才回调连接丢失，这里与链路状态联合判定，
// 避免该窗口内返回已失效的 true。
func (c *Client) IsRunning() bool {
	return c.running.Load() && c.IsConnected()
}

// SendInterrogationCmd 发送总召唤命令
func (c *Client) SendInterrogationCmd(addr uint16) error {
	return c.doSend(&command{typeId: asdu.C_IC_NA_1, ca: asdu.CommonAddr(addr)})
}

// SendCounterInterrogationCmd 发送计数器召唤命令
func (c *Client) SendCounterInterrogationCmd(addr uint16) error {
	return c.doSend(&command{typeId: asdu.C_CI_NA_1, ca: asdu.CommonAddr(addr)})
}

// SendClockSynchronizationCmd 发送时钟同步命令
func (c *Client) SendClockSynchronizationCmd(addr uint16, t time.Time) error {
	return c.doSend(&command{typeId: asdu.C_CS_NA_1, ca: asdu.CommonAddr(addr), t: t})
}

// SendReadCmd 发送读命令
func (c *Client) SendReadCmd(addr uint16, ioa uint) error {
	return c.doSend(&command{typeId: asdu.C_RD_NA_1, ioa: asdu.InfoObjAddr(ioa), ca: asdu.CommonAddr(addr)})
}

// SendResetProcessCmd 发送复位进程命令
func (c *Client) SendResetProcessCmd(addr uint16) error {
	return c.doSend(&command{typeId: asdu.C_RP_NA_1, ca: asdu.CommonAddr(addr)})
}

// SendTestCmd 发送测试命令
func (c *Client) SendTestCmd(addr uint16) error {
	return c.doSend(&command{typeId: asdu.C_TS_TA_1, ca: asdu.CommonAddr(addr)})
}

// SendCmd 发送控制命令
func (c *Client) SendCmd(addr uint16, typeId asdu.TypeID, ioa asdu.InfoObjAddr, value any) error {
	cmd := &command{
		typeId: typeId,
		ioa:    ioa,
		ca:     asdu.CommonAddr(addr),
		value:  value,
		qoc: asdu.QualifierOfCommand{
			Qual:     asdu.QOCNoAdditionalDefinition,
			InSelect: false,
		},
		qos: asdu.QualifierOfSetpointCmd{
			Qual:     0,
			InSelect: false,
		},
		t: time.Now(),
	}

	return c.doSend(cmd)
}

func (c *Client) sendWithAck(ctx context.Context, coa uint16, typeId asdu.TypeID, ioa asdu.InfoObjAddr, cmd *command, opts []CommandOption) (*CommandAck, error) {
	var o commandOptions
	for _, opt := range opts {
		opt(&o)
	}
	if o.awaitAck {
		key := CommandKey(uint(coa), int(typeId), uint(ioa))
		promise, err := c.cmdReplyPool.Register(key)
		if err != nil {
			return nil, err
		}
		if err = c.doSend(cmd); err != nil {
			// 发送阶段就失败时释放占位，避免同一点位下次下发被误判为重复命令（100142）。
			c.cmdReplyPool.Reject(key, err)
			return nil, err
		}
		return promise.Await(ctx)
	}
	return nil, c.doSend(cmd)
}

func (c *Client) SendSingleCmd(ctx context.Context, coa uint16, ioa asdu.InfoObjAddr, value bool, withTime bool, opts ...CommandOption) (*CommandAck, error) {
	typeId := asdu.C_SC_NA_1
	if withTime {
		typeId = asdu.C_SC_TA_1
	}
	return c.sendWithAck(ctx, coa, typeId, ioa, &command{typeId: typeId, ca: asdu.CommonAddr(coa), ioa: ioa, value: value, qoc: asdu.QualifierOfCommand{Qual: asdu.QOCNoAdditionalDefinition, InSelect: false}, t: time.Now()}, opts)
}

func (c *Client) SendDoubleCmd(ctx context.Context, coa uint16, ioa asdu.InfoObjAddr, value asdu.DoubleCommand, withTime bool, opts ...CommandOption) (*CommandAck, error) {
	typeId := asdu.C_DC_NA_1
	if withTime {
		typeId = asdu.C_DC_TA_1
	}
	return c.sendWithAck(ctx, coa, typeId, ioa, &command{typeId: typeId, ca: asdu.CommonAddr(coa), ioa: ioa, value: value, qoc: asdu.QualifierOfCommand{Qual: asdu.QOCNoAdditionalDefinition, InSelect: false}, t: time.Now()}, opts)
}

func (c *Client) SendStepCmd(ctx context.Context, coa uint16, ioa asdu.InfoObjAddr, value asdu.StepCommand, withTime bool, opts ...CommandOption) (*CommandAck, error) {
	typeId := asdu.C_RC_NA_1
	if withTime {
		typeId = asdu.C_RC_TA_1
	}
	return c.sendWithAck(ctx, coa, typeId, ioa, &command{typeId: typeId, ca: asdu.CommonAddr(coa), ioa: ioa, value: value, qoc: asdu.QualifierOfCommand{Qual: asdu.QOCNoAdditionalDefinition, InSelect: false}, t: time.Now()}, opts)
}

func (c *Client) SendSetpointNormalizedCmd(ctx context.Context, coa uint16, ioa asdu.InfoObjAddr, value int16, withTime bool, opts ...CommandOption) (*CommandAck, error) {
	typeId := asdu.C_SE_NA_1
	if withTime {
		typeId = asdu.C_SE_TA_1
	}
	return c.sendWithAck(ctx, coa, typeId, ioa, &command{typeId: typeId, ca: asdu.CommonAddr(coa), ioa: ioa, value: value, qos: asdu.QualifierOfSetpointCmd{Qual: 0, InSelect: false}, t: time.Now()}, opts)
}

func (c *Client) SendSetpointScaledCmd(ctx context.Context, coa uint16, ioa asdu.InfoObjAddr, value int16, withTime bool, opts ...CommandOption) (*CommandAck, error) {
	typeId := asdu.C_SE_NB_1
	if withTime {
		typeId = asdu.C_SE_TB_1
	}
	return c.sendWithAck(ctx, coa, typeId, ioa, &command{typeId: typeId, ca: asdu.CommonAddr(coa), ioa: ioa, value: value, qos: asdu.QualifierOfSetpointCmd{Qual: 0, InSelect: false}, t: time.Now()}, opts)
}

func (c *Client) SendSetpointFloatCmd(ctx context.Context, coa uint16, ioa asdu.InfoObjAddr, value float32, withTime bool, opts ...CommandOption) (*CommandAck, error) {
	typeId := asdu.C_SE_NC_1
	if withTime {
		typeId = asdu.C_SE_TC_1
	}
	return c.sendWithAck(ctx, coa, typeId, ioa, &command{typeId: typeId, ca: asdu.CommonAddr(coa), ioa: ioa, value: value, qos: asdu.QualifierOfSetpointCmd{Qual: 0, InSelect: false}, t: time.Now()}, opts)
}

func (c *Client) SendBitstringCmd(ctx context.Context, coa uint16, ioa asdu.InfoObjAddr, value uint32, withTime bool, opts ...CommandOption) (*CommandAck, error) {
	typeId := asdu.C_BO_NA_1
	if withTime {
		typeId = asdu.C_BO_TA_1
	}
	return c.sendWithAck(ctx, coa, typeId, ioa, &command{typeId: typeId, ca: asdu.CommonAddr(coa), ioa: ioa, value: value, t: time.Now()}, opts)
}

// GetServerURL 获取服务器URL
func (c *Client) GetServerURL() string {
	return formatServerUrl(c.cfg)
}

// GetHost 获取服务器主机
func (c *Client) GetHost() string {
	return c.cfg.Host
}

// GetPort 获取服务器端口
func (c *Client) GetPort() int {
	return c.cfg.Port
}

// GetMetaData 获取元数据
func (c *Client) GetMetaData() map[string]any {
	return c.cfg.MetaData
}

// ResolveCommandAck resolves a pending command ACK. Used by clienthandler for ACK delivery.
func (c *Client) ResolveCommandAck(key string, ack *CommandAck) bool {
	return c.cmdReplyPool.Resolve(key, ack)
}

// RejectCommandAck rejects a pending command. Used by clienthandler for negative ACK.
func (c *Client) RejectCommandAck(key string, err error) bool {
	return c.cmdReplyPool.Reject(key, err)
}

// HasCommandAck checks whether a command key has a pending entry.
func (c *Client) HasCommandAck(key string) bool {
	return c.cmdReplyPool.Has(key)
}

// onConnectionEvent 处理连接事件，内部直接打印日志
func (c *Client) onConnectionEvent(event ConnectionEvent) {
	var eventName string
	switch event {
	case EventConnected:
		eventName = "Connected"
	case EventDisconnected:
		eventName = "Disconnected"
	case EventServerActive:
		eventName = "ServerActive"
	default:
		eventName = "Unknown"
	}
	logx.Infow("iec104 client event", logx.Field("host", c.cfg.Host), logx.Field("port", c.cfg.Port), logx.Field("event", eventName))
}

// newClientOption 创建客户端选项
func newClientOption(cfg ClientConfig) (*cs104.ClientOption, error) {
	params, err := newASDUParams(cfg)
	if err != nil {
		return nil, err
	}

	opts := cs104.NewOption()
	cfg104 := cs104.DefaultConfig()
	opts.SetConfig(cfg104)

	opts.SetParams(params)
	opts.SetAutoReconnect(cfg.AutoConnect)
	opts.SetReconnectInterval(cfg.ReconnectInterval)

	server := formatServerUrl(cfg)
	_ = opts.AddRemoteServer(server)

	return opts, nil
}

// newASDUParams 复制一份全局 ASDU 参数并替换时标时区，避免修改 asdu.ParamsWide 这个共享全局变量。
func newASDUParams(cfg ClientConfig) (*asdu.Params, error) {
	loc, err := cfg.Location()
	if err != nil {
		return nil, err
	}
	params := *asdu.ParamsWide
	params.InfoObjTimeZone = loc
	return &params, nil
}

// formatServerUrl 格式化服务器URL
func formatServerUrl(cfg ClientConfig) string {
	// 暂时只支持tcp协议，因为没有TLS字段
	server := "tcp://" + cfg.Host + ":" + strconv.Itoa(cfg.Port)
	return server
}

// command 命令结构体
type command struct {
	typeId asdu.TypeID
	ca     asdu.CommonAddr
	ioa    asdu.InfoObjAddr
	t      time.Time
	qoc    asdu.QualifierOfCommand
	qos    asdu.QualifierOfSetpointCmd
	value  any
}

// doSend 执行发送命令
func (c *Client) doSend(cmd *command) error {
	if !c.IsConnected() {
		return NotConnected
	}
	// 库层也会以 ErrNotActive 拦截未激活的 ASDU，这里提前返回可重试语义错误
	if !c.running.Load() {
		return NotStarted
	}

	coa := activationCoa()
	var err error

	switch cmd.typeId {
	case asdu.C_IC_NA_1:
		err = c.client104.InterrogationCmd(coa, cmd.ca, asdu.QOIStation)
	case asdu.C_CI_NA_1:
		qcc := asdu.QualifierCountCall{Request: asdu.QCCTotal, Freeze: asdu.QCCFrzRead}
		err = c.client104.CounterInterrogationCmd(coa, cmd.ca, qcc)
	case asdu.C_CS_NA_1:
		err = c.client104.ClockSynchronizationCmd(coa, cmd.ca, cmd.t)
	case asdu.C_RD_NA_1:
		err = c.client104.ReadCmd(coa, cmd.ca, cmd.ioa)
	case asdu.C_RP_NA_1:
		err = c.client104.ResetProcessCmd(coa, cmd.ca, asdu.QPRGeneralRest)
	case asdu.C_TS_TA_1:
		err = asdu.TestCommandCP56Time2a(c.client104, coa, cmd.ca, cmd.t)
	case asdu.C_SC_NA_1, asdu.C_SC_TA_1:
		var value bool
		value, err = cast.ToBoolE(cmd.value)
		if err != nil {
			return err
		}
		asduCmd := asdu.SingleCommandInfo{
			Ioa:   cmd.ioa,
			Value: value,
			Qoc:   cmd.qoc,
		}
		if cmd.typeId == asdu.C_SC_TA_1 {
			asduCmd.Time = cmd.t
		}
		err = asdu.SingleCmd(c.client104, cmd.typeId, coa, cmd.ca, asduCmd)
	case asdu.C_DC_NA_1, asdu.C_DC_TA_1:
		var value uint8
		value, err = cast.ToUint8E(cmd.value)
		if err != nil {
			return err
		}
		asduCmd := asdu.DoubleCommandInfo{
			Ioa:   cmd.ioa,
			Value: asdu.DoubleCommand(value),
			Qoc:   cmd.qoc,
		}
		if cmd.typeId == asdu.C_DC_TA_1 {
			asduCmd.Time = cmd.t
		}
		err = asdu.DoubleCmd(c.client104, cmd.typeId, coa, cmd.ca, asduCmd)
	case asdu.C_RC_NA_1, asdu.C_RC_TA_1:
		var value uint8
		value, err = cast.ToUint8E(cmd.value)
		if err != nil {
			return err
		}
		asduCmd := asdu.StepCommandInfo{
			Ioa:   cmd.ioa,
			Value: asdu.StepCommand(value),
			Qoc:   cmd.qoc,
		}
		if cmd.typeId == asdu.C_RC_TA_1 {
			asduCmd.Time = cmd.t
		}
		err = asdu.StepCmd(c.client104, cmd.typeId, coa, cmd.ca, asduCmd)
	case asdu.C_SE_NA_1, asdu.C_SE_TA_1:
		var value int16
		value, err = cast.ToInt16E(cmd.value)
		if err != nil {
			return err
		}
		asduCmd := asdu.SetpointCommandNormalInfo{
			Ioa:   cmd.ioa,
			Value: asdu.Normalize(value),
			Qos:   cmd.qos,
		}
		if cmd.typeId == asdu.C_SE_TA_1 {
			asduCmd.Time = cmd.t
		}
		err = asdu.SetpointCmdNormal(c.client104, cmd.typeId, coa, cmd.ca, asduCmd)
	case asdu.C_SE_NB_1, asdu.C_SE_TB_1:
		var value int16
		value, err = cast.ToInt16E(cmd.value)
		if err != nil {
			return err
		}
		asduCmd := asdu.SetpointCommandScaledInfo{
			Ioa:   cmd.ioa,
			Value: value,
			Qos:   cmd.qos,
		}
		if cmd.typeId == asdu.C_SE_TB_1 {
			asduCmd.Time = cmd.t
		}
		err = asdu.SetpointCmdScaled(c.client104, cmd.typeId, coa, cmd.ca, asduCmd)
	case asdu.C_SE_NC_1, asdu.C_SE_TC_1:
		var value float32
		value, err = cast.ToFloat32E(cmd.value)
		if err != nil {
			return err
		}
		asduCmd := asdu.SetpointCommandFloatInfo{
			Ioa:   cmd.ioa,
			Value: value,
			Qos:   cmd.qos,
		}
		if cmd.typeId == asdu.C_SE_TC_1 {
			asduCmd.Time = cmd.t
		}
		err = asdu.SetpointCmdFloat(c.client104, cmd.typeId, coa, cmd.ca, asduCmd)
	case asdu.C_BO_NA_1, asdu.C_BO_TA_1:
		var value uint32
		value, err = cast.ToUint32E(cmd.value)
		if err != nil {
			return err
		}
		asduCmd := asdu.BitsString32CommandInfo{
			Ioa:   cmd.ioa,
			Value: value,
		}
		if cmd.typeId == asdu.C_BO_TA_1 {
			asduCmd.Time = cmd.t
		}
		err = asdu.BitsString32Cmd(c.client104, cmd.typeId, coa, cmd.ca, asduCmd)
	default:
		err = fmt.Errorf("unknown type id %d", cmd.typeId)
	}

	return err
}

// activationCoa 获取激活COA
func activationCoa() asdu.CauseOfTransmission {
	return asdu.CauseOfTransmission{
		IsTest:     false,
		IsNegative: false,
		Cause:      asdu.Activation,
	}
}

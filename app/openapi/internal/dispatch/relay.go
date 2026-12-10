package dispatch

import (
	"bytes"
	"context"

	"zero-service/common/errx"
	"zero-service/third_party/extproto"

	"google.golang.org/grpc"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
)

func relay[T any, P interface {
	*T
	proto.Message
}, R proto.Message](call func(context.Context, P, ...grpc.CallOption) (R, error)) Handler {
	return func(ctx context.Context, data string) (proto.Message, error) {
		in := P(new(T))
		if err := decode(data, in); err != nil {
			return nil, err
		}
		return call(ctx, in)
	}
}

// decode 将 data 按 protojson 解析到 msg。
// 空 data 视为 {}，方便无参数方法调用；类型错误与非法 JSON 会被拒绝。
// 未知字段按 go-zero 网关惯例忽略：proto.Message 没有对应槽位，只能丢弃而非透传，
// 字段名拼错不会报错，联调时仍需对照 proto 的 json_name。
func decode(data string, msg proto.Message) error {
	raw := bytes.TrimSpace([]byte(data))
	if len(raw) == 0 {
		raw = []byte("{}")
	}
	if err := (protojson.UnmarshalOptions{DiscardUnknown: true}).Unmarshal(raw, msg); err != nil {
		return errx.NewErrorByPbCode(extproto.Code__1_00_PARAM, "data 不是合法的 protojson: %v", err)
	}
	return nil
}

// Encode 将 proto 消息编码为 protojson，保持 int64 为字符串、枚举为名称。
// EmitUnpopulated 对齐 grpc-gateway 默认行为：零值字段与空数组一律输出，
// 业务上 0 有意义的字段（count、pointType=单点遥信 等）不会被省略，由调用方自行判断。
func Encode(msg proto.Message) ([]byte, error) {
	return protojson.MarshalOptions{EmitUnpopulated: true}.Marshal(msg)
}

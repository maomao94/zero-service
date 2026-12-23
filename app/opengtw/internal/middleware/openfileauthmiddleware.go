// Code scaffolded by goctl. Safe to edit.
// goctl 1.11.0

package middleware

import "net/http"

// OpenFileAuthMiddleware multipart 文件上传鉴权：仅校验 Basic 凭据，不要求签名应用额外提供 X-Sign。
// 文件上传是 multipart/form-data，无法按 v1 JSON 整包签名协议构造 bodyHash，因此使用 Basic-only；
// JSON 文件下载地址申请接口复用 OpenAuth，按实际路径参与 X-Sign 校验。
type OpenFileAuthMiddleware struct {
	openAuth *OpenAuthMiddleware
}

func NewOpenFileAuthMiddleware(openAuth *OpenAuthMiddleware) *OpenFileAuthMiddleware {
	return &OpenFileAuthMiddleware{openAuth: openAuth}
}

func (m *OpenFileAuthMiddleware) Handle(next http.HandlerFunc) http.HandlerFunc {
	return m.openAuth.handle(next, false)
}

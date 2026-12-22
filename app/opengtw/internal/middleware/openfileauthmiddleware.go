// Code scaffolded by goctl. Safe to edit.
// goctl 1.11.0

package middleware

import "net/http"

// OpenFileAuthMiddleware 文件接口鉴权：仅校验 Basic 凭据，不要求签名应用额外提供 X-Sign。
// 用于 multipart 上传与文件临时下载地址申请等无法按 JSON 签名协议构造 body 的文件接口。
type OpenFileAuthMiddleware struct {
	openAuth *OpenAuthMiddleware
}

func NewOpenFileAuthMiddleware(openAuth *OpenAuthMiddleware) *OpenFileAuthMiddleware {
	return &OpenFileAuthMiddleware{openAuth: openAuth}
}

func (m *OpenFileAuthMiddleware) Handle(next http.HandlerFunc) http.HandlerFunc {
	return m.openAuth.handle(next, false)
}

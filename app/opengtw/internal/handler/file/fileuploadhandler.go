// Code scaffolded by goctl. Safe to edit.
// goctl 1.11.0

package file

import (
	"net/http"

	"zero-service/app/opengtw/internal/config"
	"zero-service/app/opengtw/internal/logic/file"
	"zero-service/app/opengtw/internal/svc"
	"zero-service/app/opengtw/internal/types"
	"zero-service/common/gtwx"
)

// 上传文件（multipart/form-data，字段 file）
func FileUploadHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		maxSize := svcCtx.Config.File.EffectiveMaxSize()
		// 限制整个 multipart 请求体，文件本身的上限在 logic 内精确校验。
		r.Body = http.MaxBytesReader(w, r.Body, maxSize+config.FileMultipartOverhead)

		var req types.FileUploadRequest
		l := file.NewFileUploadLogic(r.Context(), svcCtx, r)
		resp, err := l.FileUpload(&req)
		if err != nil {
			gtwx.WriteError(r.Context(), w, err)
			return
		}
		gtwx.WriteOK(r.Context(), w, resp)
	}
}

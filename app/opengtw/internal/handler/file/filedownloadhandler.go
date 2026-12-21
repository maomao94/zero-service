// Code scaffolded by goctl. Safe to edit.
// goctl 1.11.0

package file

import (
	"net/http"

	"github.com/zeromicro/go-zero/rest/httpx"
	"zero-service/app/opengtw/internal/logic/file"
	"zero-service/app/opengtw/internal/svc"
	"zero-service/app/opengtw/internal/types"
	"zero-service/common/gtwx"
)

// 下载文件（临时票据访问，不校验 Basic）
func FileDownloadHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.FileDownloadRequest
		if err := httpx.Parse(r, &req); err != nil {
			gtwx.WriteParseError(r.Context(), w, err)
			return
		}

		l := file.NewFileDownloadLogic(r.Context(), svcCtx)
		if err := l.FileDownload(&req, w, r); err != nil {
			gtwx.WriteError(r.Context(), w, err)
		}
	}
}

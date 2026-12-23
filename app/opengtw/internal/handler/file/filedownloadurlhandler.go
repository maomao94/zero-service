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
	"zero-service/third_party/extproto"

	xerrors "github.com/zeromicro/x/errors"
)

// 申请文件临时下载地址（Basic + 可选签名，仅允许申请当前应用目录内文件）
func FileDownloadUrlHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.FileDownloadUrlRequest
		if err := httpx.Parse(r, &req); err != nil {
			gtwx.WriteError(r.Context(), w, xerrors.New(int(extproto.Code__1_00_PARAM_INVALID), "请求参数不合法"))
			return
		}

		l := file.NewFileDownloadUrlLogic(r.Context(), svcCtx)
		resp, err := l.FileDownloadUrl(&req)
		if err != nil {
			gtwx.WriteError(r.Context(), w, err)
			return
		}
		gtwx.WriteOK(r.Context(), w, resp)
	}
}

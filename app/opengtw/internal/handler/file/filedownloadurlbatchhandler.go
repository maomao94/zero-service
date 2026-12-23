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

// 批量申请文件临时下载地址（Basic + 可选签名，单项失败不影响整批，单次最多 100 条）
func FileDownloadUrlBatchHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.FileDownloadUrlBatchRequest
		if err := httpx.Parse(r, &req); err != nil {
			gtwx.WriteError(r.Context(), w, xerrors.New(int(extproto.Code__1_00_PARAM_INVALID), "请求参数不合法"))
			return
		}

		l := file.NewFileDownloadUrlBatchLogic(r.Context(), svcCtx)
		resp, err := l.FileDownloadUrlBatch(&req)
		if err != nil {
			gtwx.WriteError(r.Context(), w, err)
			return
		}
		gtwx.WriteOK(r.Context(), w, resp)
	}
}

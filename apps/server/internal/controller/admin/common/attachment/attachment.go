package attachment

import (
	"net/http"
	"time"

	"github.com/gogf/gf/v2/net/ghttp"

	attachmentv1 "vogo/api/admin/common/attachment/v1"
	"vogo/internal/model"
)

// setResponseWriteDeadline 给本次响应的底层连接设置写出截止时间。GoFrame 的响应包装没有 Unwrap，
// 要用 net/http 原始的 ResponseWriter 才能设置；连接不支持时返回错误，调用方不写出任何内容。
func setResponseWriteDeadline(r *ghttp.Request, deadline time.Time) error {
	return http.NewResponseController(r.Response.Writer.ResponseWriter).SetWriteDeadline(deadline)
}

func chunkStateResponse(state *model.AttachmentChunkState) attachmentv1.ChunkState {
	return attachmentv1.ChunkState{
		UploadId: state.UploadID, ChunkSize: state.ChunkSize, ChunkCount: state.ChunkCount, ReceivedChunks: state.ReceivedChunks,
		Status: state.Status, AttachmentId: state.AttachmentID, Error: state.Error,
	}
}

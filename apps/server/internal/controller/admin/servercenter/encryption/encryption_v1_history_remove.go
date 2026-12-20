package encryption

import (
	"context"

	"vogo/api/admin/servercenter/encryption/v1"
	encryptionservice "vogo/internal/service/encryption"
)

// HistoryRemove 删除历史主密钥
func (c *ControllerV1) HistoryRemove(ctx context.Context, req *v1.HistoryRemoveReq) (*v1.HistoryRemoveRes, error) {
	return &v1.HistoryRemoveRes{}, encryptionservice.RemoveHistory(ctx, req.Ref, req.Password, req.Code)
}

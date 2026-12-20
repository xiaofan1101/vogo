package user

import (
	"context"

	"vogo/api/admin/system/user/v1"
	"vogo/internal/service/accountsecurity"
)

// PasswordChangeRequest 设置或取消管理员发起的下次登录改密要求；action 只能是 require 或 cancel，由请求结构的校验规则保证。
func (c *ControllerV1) PasswordChangeRequest(ctx context.Context, req *v1.PasswordChangeRequestReq) (*v1.PasswordChangeRequestRes, error) {
	err := c.userSvc.RequirePasswordChange(ctx, req.Ids, req.Action == "require")
	if err == nil {
		accountsecurity.RecordCompleted(ctx, false, req.Action, req.Ids...)
	}
	return &v1.PasswordChangeRequestRes{}, err
}

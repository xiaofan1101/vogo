package member

import (
	"context"

	"vogo/internal/library/i18n"
)

// memberRevokeErrorKeys 是第三方登录解绑任务失败分类（tenant_member_oauth_revoke_task.last_error_code）对应的提示编码。
var memberRevokeErrorKeys = map[string]string{
	"credential_unavailable": "member.oauth_revoke_credential_unavailable",
	"upstream_revoke_failed": "member.oauth_revoke_upstream_failed",
}

// memberRevokeErrorText 按请求语言返回解绑任务失败的说明；没有登记的分类原样返回。
func memberRevokeErrorText(ctx context.Context, code string) string {
	if key, ok := memberRevokeErrorKeys[code]; ok {
		return i18n.T(ctx, key, nil)
	}
	return code
}

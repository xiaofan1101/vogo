package passwordreset

import (
	"context"
	"strconv"

	"github.com/gogf/gf/v2/frame/g"
)

// Invitation 激活凭证与找回密码、登录短信均不互通。地址与账号绑定，收件地址改动后原邀请码失效。
func Invitation(tenant string, id int64, email string, member bool) Subject {
	realm := "admin_invite"
	if member {
		realm = "member_invite"
	}
	return Subject{Realm: realm, TenantID: tenant, Account: strconv.FormatInt(id, 10), Target: email}
}

func Cancel(ctx context.Context, subject Subject) error {
	digest, err := subjectDigest(ctx, subject)
	if err != nil {
		return err
	}
	_, err = g.Redis().Del(ctx, subjectKey(digest, "code"))
	return err
}

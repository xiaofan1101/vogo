package member

import (
	"context"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/dao"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/pgmodel"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	membersessions "vogo/internal/service/member/sessioncache"
	"vogo/internal/service/notification/inbox"
	systemsession "vogo/internal/service/system/session"
	"vogo/utility/viewtime"
)

func MemberDevices(ctx context.Context, tenant string, id int64, remove string) ([]model.SecurityDevice, error) {
	idx := membersessions.DeviceIndex(tenant, id)
	rows, err := g.Redis().Do(ctx, "ZREVRANGEBYSCORE", idx, "+inf", time.Now().Unix(), "LIMIT", 0, 100)
	if err != nil {
		return nil, err
	}
	out := []model.SecurityDevice{}
	for _, sid := range rows.Strings() {
		key := systemsession.DeviceKey(tenant, id, sid)
		if remove != "" && remove != key {
			continue
		}
		raw, err := g.Redis().Get(ctx, membersessions.Key(tenant, id, sid))
		if err != nil {
			return nil, err
		}
		source, ok := decodeMemberSession(raw.String(), sid)
		if !ok {
			continue
		}
		if remove != "" {
			return nil, membersessions.Remove(ctx, tenant, id, sid)
		}
		out = append(out, model.SecurityDevice{Key: key, IP: source.IP, Agent: source.UserAgent, LoginTime: source.LoginTime, Method: source.Method})
	}
	if remove != "" {
		return nil, inputerror.Invalid("auth.session_expired")
	}
	return out, nil
}

func CheckSecurityScopeTx(ctx context.Context, tx gdb.TX, id int64) error {
	return checkMemberDataScopeTx(ctx, tx, id)
}
func SecurityNoticeTx(ctx context.Context, tx gdb.TX, tenant string, id int64, text inbox.SystemText) error {
	return recordMemberSecurityNoticeTx(ctx, tx, tenant, id, text)
}

// SecurityBindingsTx 联系电话不是登录凭据。只为请求发短信的操作解密活跃的登录号码。
func SecurityBindingsTx(ctx context.Context, tx gdb.TX, tenant string, id int64, deliver bool, out *model.AccountSecurity) (string, error) {
	var phone entity.TenantMemberPhoneIdentity
	if err := dao.TenantMemberPhoneIdentity.Ctx(ctx).TX(tx).Fields("id,phone_cipher,phone_masked").Where(do.TenantMemberPhoneIdentity{TenantId: tenant, MemberId: id, Status: "active"}).Scan(&phone); err != nil && !pgmodel.IsNoRows(err) {
		return "", err
	}
	out.LoginPhone = phone.PhoneMasked
	out.PhoneVerified = phone.Id != 0
	if deliver && phone.Id != 0 {
		var raw string
		if err := memberOpen(ctx, tenant, phone.Id, "login-phone", phone.PhoneCipher, &raw); err != nil {
			return "", err
		}
		return raw, nil
	}
	var rows []entity.TenantMemberIdentity
	if err := dao.TenantMemberIdentity.Ctx(ctx).TX(tx).Where(do.TenantMemberIdentity{TenantId: tenant, MemberId: id}).Fields("provider,status,created_at").WhereNot("status", "unlinked").Limit(50).Scan(&rows); err != nil {
		return "", err
	}
	for _, r := range rows {
		out.Bindings = append(out.Bindings, model.SecurityBinding{Provider: r.Provider, Status: r.Status, BoundAt: viewtime.Format(r.CreatedAt)})
	}
	return "", nil
}

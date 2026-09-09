package service

import (
	"context"
	"encoding/json"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"
	"vogo/internal/bizctx"
	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	"vogo/internal/security/directory"
	"vogo/internal/security/jobpayload"
	"vogo/utility"
)

const identityEmployeePurpose = "identity_source.employee"

func applyHREmployeeTx(ctx context.Context, tx gdb.TX, source entity.AdminIdentitySource, u directory.User) (int64, error) {
	tenant := source.TenantId
	var row entity.AdminExternalIdentity
	err := identityOptional(dao.AdminExternalIdentity.Ctx(ctx).TX(tx).Where(do.AdminExternalIdentity{TenantId: tenant, SourceId: source.Id, ExternalId: u.ID}).
		Fields("id,user_id").LockUpdate().Scan(&row))
	if err != nil {
		return 0, err
	}
	if row.UserId > 0 {
		return 0, identityError("人事记录不能关联登录身份")
	}
	id := row.Id
	if id == 0 {
		id = utility.GenID()
	}
	payload, err := identityJSON(ctx, tenant, id, identityEmployeePurpose, u)
	if err != nil {
		return 0, err
	}
	status := "active"
	if !u.Active {
		status = "disabled"
	}
	values := do.AdminExternalIdentity{Username: u.Username, DisplayName: u.Name, Status: status, Reason: "", SourceVersion: source.Version, VerifiedAt: gtime.Now(), Snapshot: payload}
	if row.Id == 0 {
		values.Id = id
		values.TenantId = tenant
		values.SourceId = source.Id
		values.ExternalId = u.ID
		err = identityOne(dao.AdminExternalIdentity.Ctx(ctx).TX(tx).Data(values).Insert())
	} else {
		err = identityOne(dao.AdminExternalIdentity.Ctx(ctx).TX(tx).Where(do.AdminExternalIdentity{TenantId: tenant, SourceId: source.Id, Id: id}).Data(values).Update())
	}
	// No AdminUser, authentication binding, session, or role mutation occurs here.
	return 0, err
}

func employeeFields(ctx context.Context, row entity.AdminExternalIdentity, out *model.IdentityAccount) error {
	if row.Snapshot == nil {
		return directory.ErrIncomplete
	}
	key, err := jobpayload.Key(ctx)
	if err != nil {
		return err
	}
	data, _, err := jobpayload.DecryptJSONObject(key, bizctx.TenantID(ctx), row.Id, identityEmployeePurpose, row.Snapshot.Map())
	if err != nil {
		return identityError("员工记录解密失败")
	}
	raw, err := json.Marshal(data)
	if err != nil {
		return err
	}
	var u directory.User
	if json.Unmarshal(raw, &u) != nil || u.ID != row.ExternalId {
		return directory.ErrIncomplete
	}
	out.Email = u.Email
	out.Phone = u.Phone
	out.DepartmentIDs = u.DepartmentIDs
	return nil
}

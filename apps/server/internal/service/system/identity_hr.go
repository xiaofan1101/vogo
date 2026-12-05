package system

import (
	"context"
	"encoding/json"

	"vogo/internal/bizctx"
	"vogo/internal/model"
	"vogo/internal/model/entity"
	"vogo/internal/security/directory"
	"vogo/internal/security/jobpayload"
)

const IdentityEmployeePurpose = "identity_source.employee"

func employeeFields(ctx context.Context, row entity.AdminExternalIdentity, out *model.IdentityAccount) error {
	if row.Snapshot == nil {
		return directory.ErrIncomplete
	}
	key, err := jobpayload.Key(ctx)
	if err != nil {
		return err
	}
	data, _, err := jobpayload.DecryptJSONObject(key, bizctx.TenantID(ctx), row.Id, IdentityEmployeePurpose, row.Snapshot.Map())
	if err != nil {
		return identityError("identity.employee_decrypt_failed")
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

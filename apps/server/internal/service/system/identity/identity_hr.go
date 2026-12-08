package identity

import (
	"context"
	"encoding/json"

	"vogo/internal/base/bizctx"
	"vogo/internal/base/inputerror"
	"vogo/internal/model"
	"vogo/internal/model/entity"
	"vogo/internal/security/directory"
	"vogo/internal/security/envelope"
)

const IdentityEmployeePurpose = "identity_source.employee"

func init() {
	envelope.RegisterField(envelope.Field{Table: "shared.admin_external_identity", Column: "snapshot", JSON: true})
}

func employeeFields(ctx context.Context, row entity.AdminExternalIdentity, out *model.IdentityAccount) error {
	if row.Snapshot == nil {
		return directory.ErrIncomplete
	}
	data, err := envelope.DecryptJSONObject(ctx, bizctx.TenantID(ctx), row.Id, IdentityEmployeePurpose, row.Snapshot.Map())
	if err != nil {
		return inputerror.Invalid("identity.employee_decrypt_failed")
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

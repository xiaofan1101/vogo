package platformapps

import (
	"context"

	"vogo/api/admin/member/platformapps/v1"
	"vogo/internal/model"
)

func (c *ControllerV1) Update(ctx context.Context, req *v1.UpdateReq) (*v1.UpdateRes, error) {
	id, err := c.memberAuthSvc.ConfigUpdate(ctx, model.MemberAuthConfigUpdateInput{ID: req.ID, MemberAuthConfigCreateInput: model.MemberAuthConfigCreateInput{PrimaryAppID: req.PrimaryAppID, Provider: req.Provider, Name: req.Name, Mode: req.Mode, PlatformAppID: req.PlatformAppID, ClientID: req.ClientID, ClientSecret: req.ClientSecret, TeamID: req.TeamID, KeyID: req.KeyID, PrivateKey: req.PrivateKey, PublicKey: req.PublicKey, SubjectType: req.SubjectType, Status: req.Status, AllowRegistration: req.AllowRegistration, MigrationDays: req.MigrationDays, Version: req.Version}}, true)
	return &v1.UpdateRes{ID: id}, err
}

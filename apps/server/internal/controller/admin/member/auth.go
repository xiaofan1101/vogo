package member

import (
	"context"
	v1 "vogo/api/admin/member"
	"vogo/internal/model"
	"vogo/internal/service"
)

func (c *cMember) OAuthList(ctx context.Context, req *v1.OAuthListReq) (*v1.OAuthListRes, error) {
	items, err := service.MemberAuth().ConfigList(ctx, false)
	return &v1.OAuthListRes{Items: mapOAuthItems(items)}, err
}
func (c *cMember) OAuthPlatformList(ctx context.Context, req *v1.OAuthPlatformListReq) (*v1.OAuthListRes, error) {
	items, err := service.MemberAuth().ConfigList(ctx, true)
	return &v1.OAuthListRes{Items: mapOAuthItems(items)}, err
}
func (c *cMember) OAuthSave(ctx context.Context, req *v1.OAuthSaveReq) (*v1.OAuthSaveRes, error) {
	id, err := service.MemberAuth().ConfigSave(ctx, model.MemberAuthConfigInput{PrimaryAppID: req.PrimaryAppID, ID: req.ID, Provider: req.Provider, Name: req.Name, Mode: req.Mode, PlatformAppID: req.PlatformAppID, ClientID: req.ClientID, ClientSecret: req.ClientSecret, TeamID: req.TeamID, KeyID: req.KeyID, PrivateKey: req.PrivateKey, PublicKey: req.PublicKey, SubjectType: req.SubjectType, Status: req.Status, AllowRegistration: req.AllowRegistration, MigrationDays: req.MigrationDays, Version: req.Version}, false)
	return &v1.OAuthSaveRes{ID: id}, err
}
func (c *cMember) OAuthPlatformSave(ctx context.Context, req *v1.OAuthPlatformSaveReq) (*v1.OAuthSaveRes, error) {
	id, err := service.MemberAuth().ConfigSave(ctx, model.MemberAuthConfigInput{PrimaryAppID: req.PrimaryAppID, ID: req.ID, Provider: req.Provider, Name: req.Name, Mode: req.Mode, PlatformAppID: req.PlatformAppID, ClientID: req.ClientID, ClientSecret: req.ClientSecret, TeamID: req.TeamID, KeyID: req.KeyID, PrivateKey: req.PrivateKey, PublicKey: req.PublicKey, SubjectType: req.SubjectType, Status: req.Status, AllowRegistration: req.AllowRegistration, MigrationDays: req.MigrationDays, Version: req.Version}, true)
	return &v1.OAuthSaveRes{ID: id}, err
}
func (c *cMember) OAuthAvailable(ctx context.Context, req *v1.OAuthAvailableReq) (*v1.OAuthListRes, error) {
	items, err := service.MemberAuth().AvailableApps(ctx)
	return &v1.OAuthListRes{Items: mapOAuthItems(items)}, err
}
func (c *cMember) OAuthGrant(ctx context.Context, req *v1.OAuthGrantReq) (*v1.OAuthEmptyRes, error) {
	err := service.MemberAuth().GrantApp(ctx, req.AppID, req.TenantID, req.Enabled)
	return &v1.OAuthEmptyRes{}, err
}
func (c *cMember) OAuthSMSConfig(ctx context.Context, req *v1.OAuthSMSConfigReq) (*v1.OAuthSMSConfigRes, error) {
	out, err := service.MemberAuth().SMSConfig(ctx)
	response := v1.OAuthSMSConfigRes(out)
	return &response, err
}
func (c *cMember) OAuthSMSSave(ctx context.Context, req *v1.OAuthSMSSaveReq) (*v1.OAuthEmptyRes, error) {
	err := service.MemberAuth().SMSSave(ctx, model.MemberSMSConfig(req.OAuthSMSConfig))
	return &v1.OAuthEmptyRes{}, err
}

func (c *cMember) OAuthHealth(ctx context.Context, req *v1.OAuthHealthReq) (*v1.OAuthHealthRes, error) {
	return mapOAuthHealth(service.MemberAuth().Health(ctx))
}
func (c *cMember) OAuthRetryRevoke(ctx context.Context, req *v1.OAuthRetryRevokeReq) (*v1.OAuthEmptyRes, error) {
	err := service.MemberAuth().RetryRevoke(ctx, req.ID)
	return &v1.OAuthEmptyRes{}, err
}

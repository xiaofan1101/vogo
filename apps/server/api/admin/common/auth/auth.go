// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package auth

import (
	"context"

	"vogo/api/admin/common/auth/v1"
)

type IAuthV1 interface {
	IdentityAuthorize(ctx context.Context, req *v1.IdentityAuthorizeReq) (res *v1.IdentityAuthorizeRes, err error)
	IdentityCallback(ctx context.Context, req *v1.IdentityCallbackReq) (res *v1.IdentityCallbackRes, err error)
	IdentityPassword(ctx context.Context, req *v1.IdentityPasswordReq) (res *v1.IdentityPasswordRes, err error)
	IdentityProviders(ctx context.Context, req *v1.IdentityProvidersReq) (res *v1.IdentityProvidersRes, err error)
	IdentitySAMLACS(ctx context.Context, req *v1.IdentitySAMLACSReq) (res *v1.IdentitySAMLACSRes, err error)
	Login(ctx context.Context, req *v1.LoginReq) (res *v1.LoginRes, err error)
	LoginMfa(ctx context.Context, req *v1.LoginMfaReq) (res *v1.LoginMfaRes, err error)
	Logout(ctx context.Context, req *v1.LogoutReq) (res *v1.LogoutRes, err error)
	PasswordReset(ctx context.Context, req *v1.PasswordResetReq) (res *v1.PasswordResetRes, err error)
	PasswordResetOptions(ctx context.Context, req *v1.PasswordResetOptionsReq) (res *v1.PasswordResetOptionsRes, err error)
	PasswordResetSendCode(ctx context.Context, req *v1.PasswordResetSendCodeReq) (res *v1.PasswordResetSendCodeRes, err error)
}

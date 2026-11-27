package system

import (
	"context"
	"net/url"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/dbmodel"
	"vogo/internal/security/directory"
	"vogo/internal/security/requestorigin"
	"vogo/internal/tenancy"
)

// identityCallbackTrustedTx 校验身份源授权回调地址（OIDC redirect_uri、SAML ACS）属于 tenant 在服务端登记的入口，只认服务端数据：
//   - 主机名是租户表里登记给 tenant 的域名（public.tenant.domain，与按域名解析租户一样只比主机名）；
//   - tenant 是平台租户时，还可以是部署配置里明确允许的前端 Origin（server.cors.allowedOrigins / VOGO_CORS_ALLOWED_ORIGINS，
//     整个 Origin 精确比对），但主机名不能是其他租户登记的域名。
//
// 请求自身的 Host 由客户端控制，不参与判断；按 Host 解析租户时“找不到域名回退平台租户”的结果也不用来判断归属。
// 平台租户既没有登记域名、也没有配置前端 Origin 时，所有回调地址都被拒绝。
func identityCallbackTrustedTx(ctx context.Context, tx gdb.TX, tenant, target string) error {
	rejected := identityError("授权回调必须使用当前租户登记的域名，或平台部署配置中允许的前端地址")
	callback, err := url.Parse(target)
	if err != nil || callback.Hostname() == "" || (callback.Scheme != "http" && callback.Scheme != "https") {
		return rejected
	}
	columns := dao.Tenant.Columns()
	owner, err := dbmodel.PublicTX(ctx, tx, dao.Tenant).Where("LOWER("+columns.Domain+") = ?", strings.ToLower(callback.Hostname())).Value(columns.Id)
	if err != nil {
		return err
	}
	if owner.String() == tenant {
		return nil
	}
	if owner.IsEmpty() && tenant == consts.DefaultTenantId && requestorigin.IsConfiguredOrigin(ctx, callback.Scheme+"://"+callback.Host) {
		return nil
	}
	return rejected
}

// identitySourceCallbacks 返回身份源发起授权时交给 IdP 的全部回调地址：跳转登录的 redirect_uri，SAML 另有 ACS。
// LDAP 和人事数据源不走浏览器跳转，没有回调地址。SAML 缺少联邦配置时返回空 ACS，由校验拒绝，不当作没有 ACS。
func identitySourceCallbacks(cfg directory.Config) []string {
	if cfg.Kind == "ldap" || cfg.DataOnly() {
		return nil
	}
	callbacks := []string{cfg.RedirectURL}
	if cfg.Kind == "saml" {
		acs := ""
		if cfg.Federation != nil {
			acs = cfg.Federation.SAML.ACSURL
		}
		callbacks = append(callbacks, acs)
	}
	return callbacks
}

// identitySourceCallbacksTrusted 在租户事务里按当前数据复查身份源已保存的全部回调地址，逐个调用保存时的同一个校验
// identityCallbackTrustedTx。保存之后租户域名可能被修改、删除或转给其他租户，部署配置也可能去掉前端地址，
// 发起企业登录、SAML 断言回来跳转前都要复查，授权码和 SAML 结果不能送到已经不属于该租户的地址。
// 不通过时原样返回校验的配置错误，不改成凭据错误，便于管理员定位。
func identitySourceCallbacksTrusted(ctx context.Context, tenant string, cfg directory.Config) error {
	return tenancy.Service().WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		for _, target := range identitySourceCallbacks(cfg) {
			if err := identityCallbackTrustedTx(ctx, tx, tenant, target); err != nil {
				return err
			}
		}
		return nil
	})
}

package identity

import (
	"context"
	"errors"
	"net/url"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/directory"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/requestorigin"
	"vogo/internal/library/tenancy"
)

// identityCallbackTrustedTx 校验身份源授权回调地址（OIDC redirect_uri、SAML ACS）属于 tenant 在服务端登记的入口，只认服务端数据：
//   - 主机名是租户表里登记给 tenant 的域名（public.tenant.domain，与按域名解析租户一样只比主机名）；
//   - tenant 是平台租户时，还可以是平台在后台「系统配置」跨域白名单里明确允许的前端 Origin（整个 Origin 精确比对；
//     开发模式下本机来源 localhost、*.localhost、127.0.0.0/8、::1 自动允许，生产模式下一律不认），
//     但主机名不能是其他租户登记的域名。
//
// 请求自身的 Host 由客户端控制，不参与判断；按 Host 解析租户时“找不到域名回退平台租户”的结果也不用来判断归属。
// 平台租户既没有登记域名、也没有配置前端 Origin 时，所有回调地址都被拒绝（开发模式下的本机来源除外）。
// errIdentityCallbackRejected 是回调地址不属于租户时的配置错误；保存身份源时原样返回给管理员，
// 登录入口改为 identityCallbackUntrustedKey，见 identitySourceCallbacksTrusted。
var errIdentityCallbackRejected = inputerror.Invalid("identity.callback_untrusted")

// identityCallbackUntrustedKey 是登录入口（发起登录、SAML 跳转、兑换登录结果）在回调地址失效时给登录用户的提示编码：
// 登录用户无法修正配置，也不需要知道回调归属的判断规则。具体原因写入服务端日志。
const identityCallbackUntrustedKey = "identity.login_config_invalid"

func identityCallbackTrustedTx(ctx context.Context, tx gdb.TX, tenant, target string) error {
	callback, err := url.Parse(target)
	if err != nil || callback.Hostname() == "" || (callback.Scheme != "http" && callback.Scheme != "https") {
		return errIdentityCallbackRejected
	}
	columns := dao.Tenant.Columns()
	owner, err := pgmodel.PublicTX(ctx, tx, dao.Tenant).Where("LOWER("+columns.Domain+") = ?", strings.ToLower(callback.Hostname())).Value(columns.Id)
	if err != nil {
		return err
	}
	if owner.String() == tenant {
		return nil
	}
	if owner.IsEmpty() && tenant == consts.DefaultTenantId && requestorigin.IsConfiguredOrigin(ctx, callback.Scheme+"://"+callback.Host) {
		return nil
	}
	return errIdentityCallbackRejected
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
// identityCallbackTrustedTx。保存之后租户域名可能被修改、删除或转给其他租户，后台跨域白名单也可能去掉前端地址：
//   - 发起企业登录前复查，授权码和 SAML 结果不送到已经不属于该租户的地址；
//   - SAML 断言回来跳转前复查，登录结果不暂存、不跳转；
//   - 兑换登录结果前复查：发起之后（OIDC 发现、IdP 交互期间，票据有效期内）域名才转走时，新域名的持有人拿到授权码
//     和票据也兑换不了。
//
// 回调地址失效时返回通用的配置失效提示（不是凭据错误，登录用户知道该找管理员），具体原因只写服务端日志。
func identitySourceCallbacksTrusted(ctx context.Context, tenant string, sourceID int64, cfg directory.Config) error {
	err := tenancy.Service().WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		for _, target := range identitySourceCallbacks(cfg) {
			if err := identityCallbackTrustedTx(ctx, tx, tenant, target); err != nil {
				return err
			}
		}
		return nil
	})
	if errors.Is(err, errIdentityCallbackRejected) {
		g.Log().Warningf(ctx, "企业登录已拒绝：身份源的回调地址已不属于租户登记的域名或部署配置的前端地址 tenant=%s source=%d", tenant, sourceID)
		return inputerror.Invalid(identityCallbackUntrustedKey)
	}
	return err
}

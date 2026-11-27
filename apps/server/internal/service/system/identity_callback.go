package system

import (
	"context"
	"net/url"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/dbmodel"
	"vogo/internal/security/requestorigin"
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

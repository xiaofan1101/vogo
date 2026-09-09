-- Member social login: platform objects, explicit additive migration.
CREATE TABLE IF NOT EXISTS public.platform_member_oauth_app (
id bigint PRIMARY KEY,
provider varchar(24) NOT NULL CHECK(provider IN ('wechat_open','wechat_mp','qq','douyin','alipay','github','google','apple')),
name varchar(100) NOT NULL,
client_id varchar(256) NOT NULL,
identity_namespace varchar(512) NOT NULL,
credentials_cipher text NOT NULL,
status smallint NOT NULL DEFAULT 2 CHECK(status IN (1,2)),
version bigint NOT NULL DEFAULT 1 CHECK(version>0),
security_version bigint NOT NULL DEFAULT 1 CHECK(security_version>0),
created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now()
);
COMMENT ON TABLE public.platform_member_oauth_app IS '平台托管会员第三方应用；密文凭据只由认证服务和有权平台管理路径读取';

GRANT SELECT,INSERT,UPDATE,DELETE ON public.platform_member_oauth_app TO vogo_app;

CREATE TABLE IF NOT EXISTS public.platform_member_oauth_app_tenant (
id bigint PRIMARY KEY,
app_id bigint NOT NULL,
tenant_id varchar(32) NOT NULL,
status smallint NOT NULL DEFAULT 1 CHECK(status IN (1,2)),
version bigint NOT NULL DEFAULT 1 CHECK(version>0),
created_at timestamptz NOT NULL DEFAULT now(),
UNIQUE(tenant_id,app_id)
);
COMMENT ON TABLE public.platform_member_oauth_app_tenant IS '公共应用的租户授权强关联；写入时锁定有效应用和租户';

GRANT SELECT,INSERT,UPDATE,DELETE ON public.platform_member_oauth_app_tenant TO vogo_app;

CREATE TABLE IF NOT EXISTS public.platform_member_oauth_grant (
id bigint PRIMARY KEY,
app_id bigint NOT NULL,
authorization_namespace varchar(512) NOT NULL,
subject_hash varchar(64) NOT NULL,
status varchar(16) NOT NULL DEFAULT 'active' CHECK(status IN ('active','revoking','revoked')),
generation bigint NOT NULL DEFAULT 1 CHECK(generation>0),
active_reference_count bigint NOT NULL DEFAULT 0 CHECK(active_reference_count>=0),
credential_cipher text NOT NULL DEFAULT '',
updated_at timestamptz NOT NULL DEFAULT now(),
UNIQUE(authorization_namespace,subject_hash)
);
COMMENT ON TABLE public.platform_member_oauth_grant IS '共享上游授权与撤销世代；跨租户引用只供平台认证编排';

GRANT SELECT,INSERT,UPDATE,DELETE ON public.platform_member_oauth_grant TO vogo_app;

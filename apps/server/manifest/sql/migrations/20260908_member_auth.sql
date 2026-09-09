-- Member authentication: explicit additive migration for one reviewed tenant schema.
ALTER TABLE __SCHEMA__.tenant_member ADD COLUMN IF NOT EXISTS local_login_enabled boolean NOT NULL DEFAULT true;
ALTER TABLE __SCHEMA__.tenant_member ALTER COLUMN password DROP NOT NULL;
COMMENT ON COLUMN __SCHEMA__.tenant_member.local_login_enabled IS '仅允许已设置本地密码的会员通过密码登录；第三方与短信新会员默认关闭';
DO $$ BEGIN IF NOT EXISTS(SELECT 1 FROM pg_constraint WHERE conname='chk_tenant_member_local_credential' AND conrelid='__SCHEMA__.tenant_member'::regclass) THEN
ALTER TABLE __SCHEMA__.tenant_member ADD CONSTRAINT chk_tenant_member_local_credential CHECK(NOT local_login_enabled OR (password IS NOT NULL AND length(password)>0));
END IF; END $$;

CREATE TABLE IF NOT EXISTS __SCHEMA__.tenant_member_oauth_provider (
id bigint PRIMARY KEY, tenant_id varchar(32) NOT NULL,
provider varchar(24) NOT NULL CHECK(provider IN ('wechat_open','wechat_mp','qq','douyin','alipay','github','google','apple')),
mode varchar(16) NOT NULL DEFAULT 'disabled' CHECK(mode IN ('disabled','platform','custom')),
platform_app_id bigint NOT NULL DEFAULT 0 CHECK(platform_app_id>=0),
client_id varchar(256) NOT NULL DEFAULT '',
identity_namespace varchar(512) NOT NULL DEFAULT '',
credentials_cipher text NOT NULL DEFAULT '',
status smallint NOT NULL DEFAULT 2 CHECK(status IN (1,2)),
version bigint NOT NULL DEFAULT 1 CHECK(version>0),
security_version bigint NOT NULL DEFAULT 1 CHECK(security_version>0),
allow_registration boolean NOT NULL DEFAULT false,
is_primary boolean NOT NULL DEFAULT true,
migration_until timestamptz,
created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now(),
CHECK(mode<>'platform' OR platform_app_id>0)
);
COMMENT ON TABLE __SCHEMA__.tenant_member_oauth_provider IS '租户会员第三方配置；平台应用为强关联，自有凭据按租户与记录加密';

COMMENT ON COLUMN __SCHEMA__.tenant_member_oauth_provider.tenant_id IS '可信租户；ORM 显式携带并使用事务 RLS';
ALTER TABLE __SCHEMA__.tenant_member_oauth_provider ENABLE ROW LEVEL SECURITY;
ALTER TABLE __SCHEMA__.tenant_member_oauth_provider FORCE ROW LEVEL SECURITY;
DO $$ BEGIN IF NOT EXISTS(SELECT 1 FROM pg_policies WHERE schemaname='__SCHEMA_NAME__' AND tablename='tenant_member_oauth_provider' AND policyname='tenant_isolation_tenant_member_oauth_provider') THEN
CREATE POLICY tenant_isolation_tenant_member_oauth_provider ON __SCHEMA__.tenant_member_oauth_provider USING(tenant_id=current_setting('app.tenant_id',true)) WITH CHECK(tenant_id=current_setting('app.tenant_id',true));
END IF; END $$;

GRANT SELECT,INSERT,UPDATE,DELETE ON __SCHEMA__.tenant_member_oauth_provider TO vogo_app;

CREATE TABLE IF NOT EXISTS __SCHEMA__.tenant_member_identity (
id bigint PRIMARY KEY, tenant_id varchar(32) NOT NULL,
member_id bigint NOT NULL,
provider varchar(24) NOT NULL CHECK(provider IN ('wechat_open','wechat_mp','qq','douyin','alipay','github','google','apple')),
identity_namespace varchar(512) NOT NULL,
subject varchar(512) COLLATE "C" NOT NULL,
union_subject varchar(512) NOT NULL DEFAULT '',
status varchar(20) NOT NULL DEFAULT 'active' CHECK(status IN ('active','unlinked','blocked','member_deleted')),
last_provider_id bigint NOT NULL,
upstream_grant_id bigint NOT NULL DEFAULT 0,
security_version bigint NOT NULL DEFAULT 1 CHECK(security_version>0),
display_name varchar(100) NOT NULL DEFAULT '',
credential_cipher text NOT NULL DEFAULT '',
last_authenticated_at timestamptz,
created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now()
);
COMMENT ON TABLE __SCHEMA__.tenant_member_identity IS '外部身份到本租户会员的强关系；封禁与删除保留拒绝复用标记';

COMMENT ON COLUMN __SCHEMA__.tenant_member_identity.tenant_id IS '可信租户；ORM 显式携带并使用事务 RLS';
ALTER TABLE __SCHEMA__.tenant_member_identity ENABLE ROW LEVEL SECURITY;
ALTER TABLE __SCHEMA__.tenant_member_identity FORCE ROW LEVEL SECURITY;
DO $$ BEGIN IF NOT EXISTS(SELECT 1 FROM pg_policies WHERE schemaname='__SCHEMA_NAME__' AND tablename='tenant_member_identity' AND policyname='tenant_isolation_tenant_member_identity') THEN
CREATE POLICY tenant_isolation_tenant_member_identity ON __SCHEMA__.tenant_member_identity USING(tenant_id=current_setting('app.tenant_id',true)) WITH CHECK(tenant_id=current_setting('app.tenant_id',true));
END IF; END $$;

GRANT SELECT,INSERT,UPDATE,DELETE ON __SCHEMA__.tenant_member_identity TO vogo_app;

CREATE TABLE IF NOT EXISTS __SCHEMA__.tenant_member_oauth_flow (
id bigint PRIMARY KEY, tenant_id varchar(32) NOT NULL,
provider_id bigint NOT NULL,
config_version bigint NOT NULL, platform_app_version bigint NOT NULL DEFAULT 0,
state_hash varchar(64) NOT NULL,
browser_hash varchar(64) NOT NULL DEFAULT '', completion_challenge varchar(64) NOT NULL,
entry_hash varchar(64) NOT NULL, result_hash varchar(64) NOT NULL DEFAULT '',
purpose varchar(24) NOT NULL CHECK(purpose IN ('login','bind','reauth','test')),
scene varchar(24) NOT NULL, member_id bigint NOT NULL DEFAULT 0, session_version bigint NOT NULL DEFAULT 0,
session_hash varchar(64) NOT NULL DEFAULT '', qr_session_id bigint NOT NULL DEFAULT 0,
origin varchar(512) NOT NULL, return_path varchar(128) NOT NULL DEFAULT '/auth/member/callback',
status varchar(40) NOT NULL DEFAULT 'created' CHECK(status IN ('created','started','callback_received','exchanging','verified','awaiting_registration_confirmation','completed','failed','expired')),
private_cipher text NOT NULL,
expires_at timestamptz NOT NULL, result_expires_at timestamptz,
created_at timestamptz NOT NULL DEFAULT now(),
UNIQUE(tenant_id,state_hash), UNIQUE(tenant_id,entry_hash)
);
COMMENT ON TABLE __SCHEMA__.tenant_member_oauth_flow IS '短期会员授权状态机；浏览器证明与应用版本绑定；结果及私有状态加密';

COMMENT ON COLUMN __SCHEMA__.tenant_member_oauth_flow.tenant_id IS '可信租户；ORM 显式携带并使用事务 RLS';
ALTER TABLE __SCHEMA__.tenant_member_oauth_flow ENABLE ROW LEVEL SECURITY;
ALTER TABLE __SCHEMA__.tenant_member_oauth_flow FORCE ROW LEVEL SECURITY;
DO $$ BEGIN IF NOT EXISTS(SELECT 1 FROM pg_policies WHERE schemaname='__SCHEMA_NAME__' AND tablename='tenant_member_oauth_flow' AND policyname='tenant_isolation_tenant_member_oauth_flow') THEN
CREATE POLICY tenant_isolation_tenant_member_oauth_flow ON __SCHEMA__.tenant_member_oauth_flow USING(tenant_id=current_setting('app.tenant_id',true)) WITH CHECK(tenant_id=current_setting('app.tenant_id',true));
END IF; END $$;

GRANT SELECT,INSERT,UPDATE,DELETE ON __SCHEMA__.tenant_member_oauth_flow TO vogo_app;

CREATE TABLE IF NOT EXISTS __SCHEMA__.tenant_member_identity_event (
id bigint PRIMARY KEY, tenant_id varchar(32) NOT NULL,
member_id bigint NOT NULL DEFAULT 0, identity_id bigint NOT NULL DEFAULT 0,
provider varchar(24) NOT NULL DEFAULT '', action varchar(40) NOT NULL, result_code varchar(64) NOT NULL DEFAULT '',
trace_id varchar(128) NOT NULL DEFAULT '', event_at timestamptz, created_at timestamptz NOT NULL DEFAULT now()
);
ALTER TABLE __SCHEMA__.tenant_member_identity_event ADD COLUMN IF NOT EXISTS event_at timestamptz;
COMMENT ON COLUMN __SCHEMA__.tenant_member_identity_event.event_at IS '经供应商签名验证的事件时间；撤销时间水位使用，普通审计允许为空';
COMMENT ON TABLE __SCHEMA__.tenant_member_identity_event IS '会员认证审计历史快照；身份和会员允许后续失联，禁止凭据与完整号码';

COMMENT ON COLUMN __SCHEMA__.tenant_member_identity_event.tenant_id IS '可信租户；ORM 显式携带并使用事务 RLS';
ALTER TABLE __SCHEMA__.tenant_member_identity_event ENABLE ROW LEVEL SECURITY;
ALTER TABLE __SCHEMA__.tenant_member_identity_event FORCE ROW LEVEL SECURITY;
DO $$ BEGIN IF NOT EXISTS(SELECT 1 FROM pg_policies WHERE schemaname='__SCHEMA_NAME__' AND tablename='tenant_member_identity_event' AND policyname='tenant_isolation_tenant_member_identity_event') THEN
CREATE POLICY tenant_isolation_tenant_member_identity_event ON __SCHEMA__.tenant_member_identity_event USING(tenant_id=current_setting('app.tenant_id',true)) WITH CHECK(tenant_id=current_setting('app.tenant_id',true));
END IF; END $$;

GRANT SELECT,INSERT,UPDATE,DELETE ON __SCHEMA__.tenant_member_identity_event TO vogo_app;

CREATE TABLE IF NOT EXISTS __SCHEMA__.tenant_member_oauth_revoke_task (
id bigint PRIMARY KEY, tenant_id varchar(32) NOT NULL,
identity_id bigint NOT NULL DEFAULT 0, grant_id bigint NOT NULL DEFAULT 0,
provider_id bigint NOT NULL, generation bigint NOT NULL DEFAULT 1,
idempotency_key varchar(128) NOT NULL,
status varchar(16) NOT NULL DEFAULT 'pending' CHECK(status IN ('pending','running','done','failed')),
credential_cipher text NOT NULL, attempts integer NOT NULL DEFAULT 0 CHECK(attempts>=0),
next_attempt_at timestamptz NOT NULL DEFAULT now(), lease_until timestamptz,
last_error_code varchar(64) NOT NULL DEFAULT '',
created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now(),
UNIQUE(tenant_id,idempotency_key)
);
COMMENT ON TABLE __SCHEMA__.tenant_member_oauth_revoke_task IS '上游撤销队列；本地解绑先提交；共享授权强关联以世代协调';

COMMENT ON COLUMN __SCHEMA__.tenant_member_oauth_revoke_task.tenant_id IS '可信租户；ORM 显式携带并使用事务 RLS';
ALTER TABLE __SCHEMA__.tenant_member_oauth_revoke_task ENABLE ROW LEVEL SECURITY;
ALTER TABLE __SCHEMA__.tenant_member_oauth_revoke_task FORCE ROW LEVEL SECURITY;
DO $$ BEGIN IF NOT EXISTS(SELECT 1 FROM pg_policies WHERE schemaname='__SCHEMA_NAME__' AND tablename='tenant_member_oauth_revoke_task' AND policyname='tenant_isolation_tenant_member_oauth_revoke_task') THEN
CREATE POLICY tenant_isolation_tenant_member_oauth_revoke_task ON __SCHEMA__.tenant_member_oauth_revoke_task USING(tenant_id=current_setting('app.tenant_id',true)) WITH CHECK(tenant_id=current_setting('app.tenant_id',true));
END IF; END $$;

GRANT SELECT,INSERT,UPDATE,DELETE ON __SCHEMA__.tenant_member_oauth_revoke_task TO vogo_app;

CREATE TABLE IF NOT EXISTS __SCHEMA__.tenant_member_qr_session (
id bigint PRIMARY KEY, tenant_id varchar(32) NOT NULL,
provider_id bigint NOT NULL, config_version bigint NOT NULL,
scan_ticket_hash varchar(64) NOT NULL, poll_proof_hash varchar(64) NOT NULL, completion_challenge varchar(64) NOT NULL,
approved_flow_id bigint NOT NULL DEFAULT 0,
origin varchar(512) NOT NULL, device_hint varchar(200) NOT NULL DEFAULT '', display_code varchar(8) NOT NULL,
status varchar(16) NOT NULL DEFAULT 'pending' CHECK(status IN ('pending','approved','completed','cancelled','expired','registering')),
expires_at timestamptz NOT NULL, consumed_at timestamptz, created_at timestamptz NOT NULL DEFAULT now(),
UNIQUE(tenant_id,scan_ticket_hash)
);
COMMENT ON TABLE __SCHEMA__.tenant_member_qr_session IS '电脑扫码父会话；手机独立授权，只允许批准一次，目标电脑一次性消费';

COMMENT ON COLUMN __SCHEMA__.tenant_member_qr_session.tenant_id IS '可信租户；ORM 显式携带并使用事务 RLS';
ALTER TABLE __SCHEMA__.tenant_member_qr_session ENABLE ROW LEVEL SECURITY;
ALTER TABLE __SCHEMA__.tenant_member_qr_session FORCE ROW LEVEL SECURITY;
DO $$ BEGIN IF NOT EXISTS(SELECT 1 FROM pg_policies WHERE schemaname='__SCHEMA_NAME__' AND tablename='tenant_member_qr_session' AND policyname='tenant_isolation_tenant_member_qr_session') THEN
CREATE POLICY tenant_isolation_tenant_member_qr_session ON __SCHEMA__.tenant_member_qr_session USING(tenant_id=current_setting('app.tenant_id',true)) WITH CHECK(tenant_id=current_setting('app.tenant_id',true));
END IF; END $$;

GRANT SELECT,INSERT,UPDATE,DELETE ON __SCHEMA__.tenant_member_qr_session TO vogo_app;

CREATE TABLE IF NOT EXISTS __SCHEMA__.tenant_member_phone_identity (
id bigint PRIMARY KEY, tenant_id varchar(32) NOT NULL,
member_id bigint NOT NULL, phone_cipher text NOT NULL, phone_hash varchar(64) NOT NULL,
hash_key_version varchar(64) NOT NULL, phone_masked varchar(32) NOT NULL,
status varchar(20) NOT NULL DEFAULT 'active' CHECK(status IN ('active','unlinked','blocked','member_deleted')),
verified_at timestamptz NOT NULL, security_version bigint NOT NULL DEFAULT 1 CHECK(security_version>0),
created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now()
);
COMMENT ON TABLE __SCHEMA__.tenant_member_phone_identity IS '已验证登录手机号强关联；联系资料修改不能改变本表';

COMMENT ON COLUMN __SCHEMA__.tenant_member_phone_identity.tenant_id IS '可信租户；ORM 显式携带并使用事务 RLS';
ALTER TABLE __SCHEMA__.tenant_member_phone_identity ENABLE ROW LEVEL SECURITY;
ALTER TABLE __SCHEMA__.tenant_member_phone_identity FORCE ROW LEVEL SECURITY;
DO $$ BEGIN IF NOT EXISTS(SELECT 1 FROM pg_policies WHERE schemaname='__SCHEMA_NAME__' AND tablename='tenant_member_phone_identity' AND policyname='tenant_isolation_tenant_member_phone_identity') THEN
CREATE POLICY tenant_isolation_tenant_member_phone_identity ON __SCHEMA__.tenant_member_phone_identity USING(tenant_id=current_setting('app.tenant_id',true)) WITH CHECK(tenant_id=current_setting('app.tenant_id',true));
END IF; END $$;

GRANT SELECT,INSERT,UPDATE,DELETE ON __SCHEMA__.tenant_member_phone_identity TO vogo_app;

CREATE TABLE IF NOT EXISTS __SCHEMA__.tenant_member_sms_config (
id bigint PRIMARY KEY, tenant_id varchar(32) NOT NULL UNIQUE,
enabled boolean NOT NULL DEFAULT false, allow_registration boolean NOT NULL DEFAULT false,
template_id bigint NOT NULL DEFAULT 0,
config_version bigint NOT NULL DEFAULT 1 CHECK(config_version>0), security_version bigint NOT NULL DEFAULT 1 CHECK(security_version>0),
allowed_prefixes jsonb NOT NULL DEFAULT '["+86"]' CHECK(jsonb_typeof(allowed_prefixes)='array'),
hour_limit integer NOT NULL DEFAULT 5 CHECK(hour_limit BETWEEN 1 AND 20),
day_limit integer NOT NULL DEFAULT 10 CHECK(day_limit BETWEEN 1 AND 100),
tenant_day_limit integer NOT NULL DEFAULT 1000 CHECK(tenant_day_limit BETWEEN 1 AND 100000),
updated_at timestamptz NOT NULL DEFAULT now()
);
COMMENT ON TABLE __SCHEMA__.tenant_member_sms_config IS '租户会员短信认证配置；模板和通知通道为启用时校验的强引用';

COMMENT ON COLUMN __SCHEMA__.tenant_member_sms_config.tenant_id IS '可信租户；ORM 显式携带并使用事务 RLS';
ALTER TABLE __SCHEMA__.tenant_member_sms_config ENABLE ROW LEVEL SECURITY;
ALTER TABLE __SCHEMA__.tenant_member_sms_config FORCE ROW LEVEL SECURITY;
DO $$ BEGIN IF NOT EXISTS(SELECT 1 FROM pg_policies WHERE schemaname='__SCHEMA_NAME__' AND tablename='tenant_member_sms_config' AND policyname='tenant_isolation_tenant_member_sms_config') THEN
CREATE POLICY tenant_isolation_tenant_member_sms_config ON __SCHEMA__.tenant_member_sms_config USING(tenant_id=current_setting('app.tenant_id',true)) WITH CHECK(tenant_id=current_setting('app.tenant_id',true));
END IF; END $$;

GRANT SELECT,INSERT,UPDATE,DELETE ON __SCHEMA__.tenant_member_sms_config TO vogo_app;

CREATE TABLE IF NOT EXISTS __SCHEMA__.tenant_member_sms_challenge (
id bigint PRIMARY KEY, tenant_id varchar(32) NOT NULL,
phone_hash varchar(64) NOT NULL, key_version varchar(64) NOT NULL,
phone_cipher text NOT NULL, purpose varchar(24) NOT NULL CHECK(purpose IN ('login','bind_phone','change_phone','reauth')),
generation bigint NOT NULL CHECK(generation>0), code_mac varchar(64) NOT NULL,
browser_challenge varchar(64) NOT NULL,
member_id bigint NOT NULL DEFAULT 0, session_version bigint NOT NULL DEFAULT 0, session_hash varchar(64) NOT NULL DEFAULT '',
config_version bigint NOT NULL,
attempts integer NOT NULL DEFAULT 0 CHECK(attempts BETWEEN 0 AND 5),
request_id varchar(64) NOT NULL, send_log_id bigint NOT NULL DEFAULT 0,
delivery_status varchar(16) NOT NULL DEFAULT 'sending' CHECK(delivery_status IN ('sending','sent','failed','unknown')),
status varchar(20) NOT NULL DEFAULT 'active' CHECK(status IN ('active','verified','completed','expired','failed')),
operation_hash varchar(64) NOT NULL DEFAULT '',
expires_at timestamptz NOT NULL, consumed_at timestamptz, created_at timestamptz NOT NULL DEFAULT now(),
UNIQUE(tenant_id,request_id)
);
COMMENT ON TABLE __SCHEMA__.tenant_member_sms_challenge IS '一次性验证码挑战；MAC 不可枚举，错误计数必须提交，明文码永不保存';

COMMENT ON COLUMN __SCHEMA__.tenant_member_sms_challenge.tenant_id IS '可信租户；ORM 显式携带并使用事务 RLS';
ALTER TABLE __SCHEMA__.tenant_member_sms_challenge ENABLE ROW LEVEL SECURITY;
ALTER TABLE __SCHEMA__.tenant_member_sms_challenge FORCE ROW LEVEL SECURITY;
DO $$ BEGIN IF NOT EXISTS(SELECT 1 FROM pg_policies WHERE schemaname='__SCHEMA_NAME__' AND tablename='tenant_member_sms_challenge' AND policyname='tenant_isolation_tenant_member_sms_challenge') THEN
CREATE POLICY tenant_isolation_tenant_member_sms_challenge ON __SCHEMA__.tenant_member_sms_challenge USING(tenant_id=current_setting('app.tenant_id',true)) WITH CHECK(tenant_id=current_setting('app.tenant_id',true));
END IF; END $$;

GRANT SELECT,INSERT,UPDATE,DELETE ON __SCHEMA__.tenant_member_sms_challenge TO vogo_app;

CREATE TABLE IF NOT EXISTS __SCHEMA__.tenant_member_sms_budget (
id bigint PRIMARY KEY, tenant_id varchar(32) NOT NULL,
bucket_kind varchar(24) NOT NULL, bucket_key_hash varchar(64) NOT NULL,
window_start timestamptz NOT NULL,
reserved_count bigint NOT NULL DEFAULT 0 CHECK(reserved_count>=0),
generation bigint NOT NULL DEFAULT 0 CHECK(generation>=0), last_sent_at timestamptz,
expires_at timestamptz NOT NULL,
UNIQUE(tenant_id,bucket_kind,bucket_key_hash,window_start)
);
COMMENT ON TABLE __SCHEMA__.tenant_member_sms_budget IS '持久化短信额度与号码发送代次互斥；失败或未知发送不自动返还费用预算';

COMMENT ON COLUMN __SCHEMA__.tenant_member_sms_budget.tenant_id IS '可信租户；ORM 显式携带并使用事务 RLS';
ALTER TABLE __SCHEMA__.tenant_member_sms_budget ENABLE ROW LEVEL SECURITY;
ALTER TABLE __SCHEMA__.tenant_member_sms_budget FORCE ROW LEVEL SECURITY;
DO $$ BEGIN IF NOT EXISTS(SELECT 1 FROM pg_policies WHERE schemaname='__SCHEMA_NAME__' AND tablename='tenant_member_sms_budget' AND policyname='tenant_isolation_tenant_member_sms_budget') THEN
CREATE POLICY tenant_isolation_tenant_member_sms_budget ON __SCHEMA__.tenant_member_sms_budget USING(tenant_id=current_setting('app.tenant_id',true)) WITH CHECK(tenant_id=current_setting('app.tenant_id',true));
END IF; END $$;

GRANT SELECT,INSERT,UPDATE,DELETE ON __SCHEMA__.tenant_member_sms_budget TO vogo_app;

CREATE TABLE IF NOT EXISTS __SCHEMA__.tenant_member_operation_grant (
id bigint PRIMARY KEY, tenant_id varchar(32) NOT NULL,
member_id bigint NOT NULL, session_version bigint NOT NULL, session_hash varchar(64) NOT NULL,
proof_hash varchar(64) NOT NULL, action varchar(32) NOT NULL, source_kind varchar(16) NOT NULL,
source_id bigint NOT NULL DEFAULT 0, target_hash varchar(64) NOT NULL DEFAULT '',
expires_at timestamptz NOT NULL, consumed_at timestamptz,
UNIQUE(tenant_id,proof_hash)
);
COMMENT ON TABLE __SCHEMA__.tenant_member_operation_grant IS '一次性凭据变更许可；绑定当前会员和会话，验证入口仅可用于指定操作';

COMMENT ON COLUMN __SCHEMA__.tenant_member_operation_grant.tenant_id IS '可信租户；ORM 显式携带并使用事务 RLS';
ALTER TABLE __SCHEMA__.tenant_member_operation_grant ENABLE ROW LEVEL SECURITY;
ALTER TABLE __SCHEMA__.tenant_member_operation_grant FORCE ROW LEVEL SECURITY;
DO $$ BEGIN IF NOT EXISTS(SELECT 1 FROM pg_policies WHERE schemaname='__SCHEMA_NAME__' AND tablename='tenant_member_operation_grant' AND policyname='tenant_isolation_tenant_member_operation_grant') THEN
CREATE POLICY tenant_isolation_tenant_member_operation_grant ON __SCHEMA__.tenant_member_operation_grant USING(tenant_id=current_setting('app.tenant_id',true)) WITH CHECK(tenant_id=current_setting('app.tenant_id',true));
END IF; END $$;

GRANT SELECT,INSERT,UPDATE,DELETE ON __SCHEMA__.tenant_member_operation_grant TO vogo_app;
CREATE UNIQUE INDEX IF NOT EXISTS uk_member_oauth_primary ON __SCHEMA__.tenant_member_oauth_provider(tenant_id,provider) WHERE is_primary;
CREATE UNIQUE INDEX IF NOT EXISTS uk_member_identity_subject ON __SCHEMA__.tenant_member_identity(tenant_id,provider,identity_namespace,subject) WHERE status<>'unlinked';
CREATE UNIQUE INDEX IF NOT EXISTS uk_member_identity_account ON __SCHEMA__.tenant_member_identity(tenant_id,member_id,provider,identity_namespace) WHERE status='active';
CREATE UNIQUE INDEX IF NOT EXISTS uk_member_phone_subject ON __SCHEMA__.tenant_member_phone_identity(tenant_id,phone_hash) WHERE status<>'unlinked';
CREATE UNIQUE INDEX IF NOT EXISTS uk_member_phone_account ON __SCHEMA__.tenant_member_phone_identity(tenant_id,member_id) WHERE status='active';
CREATE INDEX IF NOT EXISTS idx_tenant_member_oauth_flow_expiry ON __SCHEMA__.tenant_member_oauth_flow(tenant_id,expires_at,id);
CREATE INDEX IF NOT EXISTS idx_tenant_member_qr_session_expiry ON __SCHEMA__.tenant_member_qr_session(tenant_id,expires_at,id);
CREATE INDEX IF NOT EXISTS idx_tenant_member_sms_challenge_expiry ON __SCHEMA__.tenant_member_sms_challenge(tenant_id,expires_at,id);
CREATE INDEX IF NOT EXISTS idx_tenant_member_sms_budget_expiry ON __SCHEMA__.tenant_member_sms_budget(tenant_id,expires_at,id);
CREATE INDEX IF NOT EXISTS idx_tenant_member_operation_grant_expiry ON __SCHEMA__.tenant_member_operation_grant(tenant_id,expires_at,id);
CREATE INDEX IF NOT EXISTS idx_member_identity_events_retention ON __SCHEMA__.tenant_member_identity_event(tenant_id,created_at,id);
CREATE UNIQUE INDEX IF NOT EXISTS uq_member_identity_event_watermark ON __SCHEMA__.tenant_member_identity_event(tenant_id,provider,action,result_code) WHERE identity_id=0 AND action IN ('consent_watermark','deleted_watermark');
CREATE INDEX IF NOT EXISTS idx_member_identity_event_receipt ON __SCHEMA__.tenant_member_identity_event(tenant_id,identity_id,result_code) WHERE action='upstream_event';
CREATE INDEX IF NOT EXISTS idx_member_revoke_schedule ON __SCHEMA__.tenant_member_oauth_revoke_task(tenant_id,status,next_attempt_at,id);
CREATE INDEX IF NOT EXISTS idx_member_sms_phone_generation ON __SCHEMA__.tenant_member_sms_challenge(tenant_id,phone_hash,purpose,generation DESC);
CREATE INDEX IF NOT EXISTS idx_member_identity_provider ON __SCHEMA__.tenant_member_identity(tenant_id,last_provider_id,status,id);

DO $member_menu$ BEGIN IF '__SCHEMA_NAME__'='shared' THEN

-- Member authentication menus: only the default tenant template is granted here.
INSERT INTO shared.admin_menu(id,tenant_id,pid,level,tree_path,name,title,path,component,icon,type,auth_code,status,sort,created_at,updated_at) VALUES
(2300,'default',600,2,'0/600/','MemberAuth','登陆配置','/member/auth','#/views/member/auth/index.vue','lucide:shield-check',2,'',1,10,NOW(),NOW()),
(2301,'default',600,2,'0/600/','PlatformMemberOAuthApps','登陆应用','/member/platform-apps','#/views/member/auth/index.vue','lucide:shield-check',2,'platform:member-oauth-app:list',1,11,NOW(),NOW()),
(23010,'default',2300,3,'0/600/2300/','MemberAuthPermission0','查看会员登录配置','','','lucide:shield-check',3,'member:oauth-provider:list',1,0,NOW(),NOW()),
(23011,'default',2300,3,'0/600/2300/','MemberAuthPermission1','管理会员登录配置','','','lucide:shield-check',3,'member:oauth-provider:manage',1,1,NOW(),NOW()),
(23012,'default',2300,3,'0/600/2300/','MemberAuthPermission2','切换会员登录应用','','','lucide:shield-check',3,'member:oauth-provider:switch',1,2,NOW(),NOW()),
(23013,'default',2300,3,'0/600/2300/','MemberAuthPermission3','查看短信登录配置','','','lucide:shield-check',3,'member:sms-login:view',1,3,NOW(),NOW()),
(23014,'default',2300,3,'0/600/2300/','MemberAuthPermission4','管理短信登录配置','','','lucide:shield-check',3,'member:sms-login:manage',1,4,NOW(),NOW()),
(23015,'default',2300,3,'0/600/2300/','MemberAuthPermission5','启停短信登录','','','lucide:shield-check',3,'member:sms-login:status',1,5,NOW(),NOW()),
(23016,'default',2301,3,'0/600/2301/','MemberAuthPermission6','查看公共登录应用','','','lucide:shield-check',3,'platform:member-oauth-app:list',1,6,NOW(),NOW()),
(23017,'default',2301,3,'0/600/2301/','MemberAuthPermission7','管理公共登录应用','','','lucide:shield-check',3,'platform:member-oauth-app:manage',1,7,NOW(),NOW()),
(23018,'default',2301,3,'0/600/2301/','MemberAuthPermission8','启停公共登录应用','','','lucide:shield-check',3,'platform:member-oauth-app:disable',1,8,NOW(),NOW()),
(23019,'default',2301,3,'0/600/2301/','MemberAuthPermission9','授权租户使用公共应用','','','lucide:shield-check',3,'platform:member-oauth-app:grant',1,9,NOW(),NOW())
ON CONFLICT (id) DO NOTHING;
INSERT INTO shared.admin_role_menu(id,tenant_id,role_id,menu_id,created_at) SELECT 23000000+m.id,'default',r.id,m.id,NOW() FROM shared.admin_menu m JOIN shared.admin_role r ON r.tenant_id='default' AND r.code='superadmin' AND r.deleted_at IS NULL WHERE m.tenant_id='default' AND m.id IN (2300,2301,23010,23011,23012,23013,23014,23015,23016,23017,23018,23019) AND NOT EXISTS(SELECT 1 FROM shared.admin_role_menu rm WHERE rm.tenant_id='default' AND rm.role_id=r.id AND rm.menu_id=m.id AND rm.deleted_at IS NULL) ON CONFLICT (id) DO NOTHING;
END IF; END $member_menu$;

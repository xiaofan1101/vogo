-- Enterprise identity sources: explicit additive migration; run against one reviewed schema.
ALTER TABLE __SCHEMA__.admin_user ADD COLUMN IF NOT EXISTS local_login_enabled boolean NOT NULL DEFAULT true;
ALTER TABLE __SCHEMA__.admin_user ADD COLUMN IF NOT EXISTS identity_source_id bigint NOT NULL DEFAULT 0;
ALTER TABLE __SCHEMA__.admin_user ALTER COLUMN password DROP NOT NULL;
ALTER TABLE __SCHEMA__.admin_dept ADD COLUMN IF NOT EXISTS identity_source_id bigint NOT NULL DEFAULT 0;
COMMENT ON COLUMN __SCHEMA__.admin_user.local_login_enabled IS '本地密码登录开关；目录账号默认关闭，不允许普通资料编辑修改';
COMMENT ON COLUMN __SCHEMA__.admin_user.identity_source_id IS '后台账号身份源；0 为本地账号；会员账号不使用该字段';
COMMENT ON COLUMN __SCHEMA__.admin_dept.identity_source_id IS '组织同步来源；0 为手工部门，来源部门禁止手工修改组织归属';
DO $$ BEGIN
 IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname='chk_admin_user_local_credential' AND conrelid='__SCHEMA__.admin_user'::regclass) THEN
 ALTER TABLE __SCHEMA__.admin_user ADD CONSTRAINT chk_admin_user_local_credential CHECK (NOT local_login_enabled OR (password IS NOT NULL AND length(password)>0));
 END IF;
END $$;

CREATE TABLE IF NOT EXISTS __SCHEMA__.admin_identity_source (
 id bigint PRIMARY KEY,
 tenant_id varchar(32) NOT NULL,
 name varchar(128) NOT NULL,
kind varchar(16) NOT NULL CHECK(kind IN ('ldap','wecom','lark','feishu','dingtalk')),
status smallint NOT NULL DEFAULT 2 CHECK(status IN (1,2)),
version bigint NOT NULL DEFAULT 1 CHECK(version>0),
settings jsonb NOT NULL DEFAULT '{}' CHECK(jsonb_typeof(settings)='object'),
auto_create boolean NOT NULL DEFAULT false,
sync_interval integer NOT NULL DEFAULT 3600 CHECK(sync_interval BETWEEN 300 AND 86400),
stale_seconds integer NOT NULL DEFAULT 600 CHECK(stale_seconds BETWEEN 60 AND 3600),
max_revoke_percent integer NOT NULL DEFAULT 20 CHECK(max_revoke_percent BETWEEN 0 AND 100),
root_dept_id bigint NOT NULL DEFAULT 0,
next_sync_at timestamptz,
last_sync_at timestamptz,
last_error varchar(256) NOT NULL DEFAULT '',
created_by bigint, updated_by bigint,
created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now()
);
COMMENT ON TABLE __SCHEMA__.admin_identity_source IS '后台企业身份源连接、同步策略及乐观配置版本';
COMMENT ON COLUMN __SCHEMA__.admin_identity_source.tenant_id IS '可信租户上下文，显式查询条件与强制 RLS 同时生效';
ALTER TABLE __SCHEMA__.admin_identity_source ENABLE ROW LEVEL SECURITY;
ALTER TABLE __SCHEMA__.admin_identity_source FORCE ROW LEVEL SECURITY;
DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_policies WHERE schemaname='__SCHEMA_NAME__' AND tablename='admin_identity_source' AND policyname='tenant_isolation_admin_identity_source') THEN
 CREATE POLICY tenant_isolation_admin_identity_source ON __SCHEMA__.admin_identity_source USING(tenant_id=current_setting('app.tenant_id',true)) WITH CHECK(tenant_id=current_setting('app.tenant_id',true));
END IF; END $$;
GRANT SELECT,INSERT,UPDATE,DELETE ON __SCHEMA__.admin_identity_source TO vogo_app;

CREATE TABLE IF NOT EXISTS __SCHEMA__.admin_external_identity (
 id bigint PRIMARY KEY,
 tenant_id varchar(32) NOT NULL,
 source_id bigint NOT NULL,
external_id varchar(512) NOT NULL,
user_id bigint,
username varchar(128) NOT NULL,
display_name varchar(128) NOT NULL DEFAULT '',
status varchar(16) NOT NULL DEFAULT 'active' CHECK(status IN ('active','disabled','revoked','missing','conflict')),
verified_at timestamptz,
valid_until timestamptz,
source_version bigint NOT NULL DEFAULT 0,
snapshot jsonb NOT NULL DEFAULT '{}' CHECK(jsonb_typeof(snapshot)='object'),
reason varchar(256) NOT NULL DEFAULT '',
delete_batch_id bigint,
created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now(),
UNIQUE(tenant_id,source_id,external_id)
);
COMMENT ON TABLE __SCHEMA__.admin_external_identity IS '后台账号的稳定企业身份绑定；撤销记录防止自动重建';
COMMENT ON COLUMN __SCHEMA__.admin_external_identity.tenant_id IS '可信租户上下文，显式查询条件与强制 RLS 同时生效';
ALTER TABLE __SCHEMA__.admin_external_identity ENABLE ROW LEVEL SECURITY;
ALTER TABLE __SCHEMA__.admin_external_identity FORCE ROW LEVEL SECURITY;
DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_policies WHERE schemaname='__SCHEMA_NAME__' AND tablename='admin_external_identity' AND policyname='tenant_isolation_admin_external_identity') THEN
 CREATE POLICY tenant_isolation_admin_external_identity ON __SCHEMA__.admin_external_identity USING(tenant_id=current_setting('app.tenant_id',true)) WITH CHECK(tenant_id=current_setting('app.tenant_id',true));
END IF; END $$;
GRANT SELECT,INSERT,UPDATE,DELETE ON __SCHEMA__.admin_external_identity TO vogo_app;

CREATE TABLE IF NOT EXISTS __SCHEMA__.admin_identity_org_unit (
 id bigint PRIMARY KEY,
 tenant_id varchar(32) NOT NULL,
 source_id bigint NOT NULL,
external_id varchar(512) NOT NULL,
parent_external_id varchar(512) NOT NULL DEFAULT '',
dept_id bigint NOT NULL,
status varchar(16) NOT NULL DEFAULT 'active' CHECK(status IN ('active','missing','revoked')),
updated_at timestamptz NOT NULL DEFAULT now(),
UNIQUE(tenant_id,source_id,external_id), UNIQUE(tenant_id,dept_id)
);
COMMENT ON TABLE __SCHEMA__.admin_identity_org_unit IS '企业组织单位与本地部门的稳定映射';
COMMENT ON COLUMN __SCHEMA__.admin_identity_org_unit.tenant_id IS '可信租户上下文，显式查询条件与强制 RLS 同时生效';
ALTER TABLE __SCHEMA__.admin_identity_org_unit ENABLE ROW LEVEL SECURITY;
ALTER TABLE __SCHEMA__.admin_identity_org_unit FORCE ROW LEVEL SECURITY;
DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_policies WHERE schemaname='__SCHEMA_NAME__' AND tablename='admin_identity_org_unit' AND policyname='tenant_isolation_admin_identity_org_unit') THEN
 CREATE POLICY tenant_isolation_admin_identity_org_unit ON __SCHEMA__.admin_identity_org_unit USING(tenant_id=current_setting('app.tenant_id',true)) WITH CHECK(tenant_id=current_setting('app.tenant_id',true));
END IF; END $$;
GRANT SELECT,INSERT,UPDATE,DELETE ON __SCHEMA__.admin_identity_org_unit TO vogo_app;

CREATE TABLE IF NOT EXISTS __SCHEMA__.admin_identity_mapping (
 id bigint PRIMARY KEY,
 tenant_id varchar(32) NOT NULL,
 source_id bigint NOT NULL,
external_group varchar(512) NOT NULL,
role_id bigint NOT NULL,
created_at timestamptz NOT NULL DEFAULT now(),
UNIQUE(tenant_id,source_id,external_group,role_id)
);
COMMENT ON TABLE __SCHEMA__.admin_identity_mapping IS '企业准入组到本地非内置角色的显式映射';
COMMENT ON COLUMN __SCHEMA__.admin_identity_mapping.tenant_id IS '可信租户上下文，显式查询条件与强制 RLS 同时生效';
ALTER TABLE __SCHEMA__.admin_identity_mapping ENABLE ROW LEVEL SECURITY;
ALTER TABLE __SCHEMA__.admin_identity_mapping FORCE ROW LEVEL SECURITY;
DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_policies WHERE schemaname='__SCHEMA_NAME__' AND tablename='admin_identity_mapping' AND policyname='tenant_isolation_admin_identity_mapping') THEN
 CREATE POLICY tenant_isolation_admin_identity_mapping ON __SCHEMA__.admin_identity_mapping USING(tenant_id=current_setting('app.tenant_id',true)) WITH CHECK(tenant_id=current_setting('app.tenant_id',true));
END IF; END $$;
GRANT SELECT,INSERT,UPDATE,DELETE ON __SCHEMA__.admin_identity_mapping TO vogo_app;

CREATE TABLE IF NOT EXISTS __SCHEMA__.admin_identity_role_grant (
 id bigint PRIMARY KEY,
 tenant_id varchar(32) NOT NULL,
 source_id bigint NOT NULL,
identity_id bigint NOT NULL,
mapping_id bigint NOT NULL,
user_id bigint NOT NULL,
role_id bigint NOT NULL,
created_at timestamptz NOT NULL DEFAULT now(),
UNIQUE(tenant_id,identity_id,mapping_id)
);
COMMENT ON TABLE __SCHEMA__.admin_identity_role_grant IS '企业目录派生角色授权，与手工角色授权分开保存';
COMMENT ON COLUMN __SCHEMA__.admin_identity_role_grant.tenant_id IS '可信租户上下文，显式查询条件与强制 RLS 同时生效';
ALTER TABLE __SCHEMA__.admin_identity_role_grant ENABLE ROW LEVEL SECURITY;
ALTER TABLE __SCHEMA__.admin_identity_role_grant FORCE ROW LEVEL SECURITY;
DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_policies WHERE schemaname='__SCHEMA_NAME__' AND tablename='admin_identity_role_grant' AND policyname='tenant_isolation_admin_identity_role_grant') THEN
 CREATE POLICY tenant_isolation_admin_identity_role_grant ON __SCHEMA__.admin_identity_role_grant USING(tenant_id=current_setting('app.tenant_id',true)) WITH CHECK(tenant_id=current_setting('app.tenant_id',true));
END IF; END $$;
GRANT SELECT,INSERT,UPDATE,DELETE ON __SCHEMA__.admin_identity_role_grant TO vogo_app;

CREATE TABLE IF NOT EXISTS __SCHEMA__.admin_identity_sync_run (
 id bigint PRIMARY KEY,
 tenant_id varchar(32) NOT NULL,
 source_id bigint NOT NULL,
source_version bigint NOT NULL,
mode varchar(16) NOT NULL CHECK(mode IN ('preview','scheduled')),
status varchar(16) NOT NULL DEFAULT 'queued' CHECK(status IN ('queued','running','ready','applied','failed')),
actor_id bigint NOT NULL DEFAULT 0,
lease_until timestamptz,
snapshot jsonb NOT NULL DEFAULT '{}' CHECK(jsonb_typeof(snapshot)='object'),
summary jsonb NOT NULL DEFAULT '{}' CHECK(jsonb_typeof(summary)='object'),
error_message varchar(256) NOT NULL DEFAULT '',
created_at timestamptz NOT NULL DEFAULT now(), finished_at timestamptz
);
COMMENT ON TABLE __SCHEMA__.admin_identity_sync_run IS '组织同步租约、预览和执行汇总；终态保留 30 天';
COMMENT ON COLUMN __SCHEMA__.admin_identity_sync_run.tenant_id IS '可信租户上下文，显式查询条件与强制 RLS 同时生效';
ALTER TABLE __SCHEMA__.admin_identity_sync_run ENABLE ROW LEVEL SECURITY;
ALTER TABLE __SCHEMA__.admin_identity_sync_run FORCE ROW LEVEL SECURITY;
DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_policies WHERE schemaname='__SCHEMA_NAME__' AND tablename='admin_identity_sync_run' AND policyname='tenant_isolation_admin_identity_sync_run') THEN
 CREATE POLICY tenant_isolation_admin_identity_sync_run ON __SCHEMA__.admin_identity_sync_run USING(tenant_id=current_setting('app.tenant_id',true)) WITH CHECK(tenant_id=current_setting('app.tenant_id',true));
END IF; END $$;
GRANT SELECT,INSERT,UPDATE,DELETE ON __SCHEMA__.admin_identity_sync_run TO vogo_app;

CREATE TABLE IF NOT EXISTS __SCHEMA__.admin_identity_sync_item (
 id bigint PRIMARY KEY,
 tenant_id varchar(32) NOT NULL,
 run_id bigint NOT NULL,
object_type varchar(16) NOT NULL CHECK(object_type IN ('user','department')),
external_id varchar(512) NOT NULL,
name varchar(128) NOT NULL DEFAULT '',
action varchar(16) NOT NULL CHECK(action IN ('create','update','revoke','conflict','skip')),
reason varchar(256) NOT NULL DEFAULT '',
created_at timestamptz NOT NULL DEFAULT now(),
UNIQUE(tenant_id,run_id,object_type,external_id)
);
COMMENT ON TABLE __SCHEMA__.admin_identity_sync_item IS '组织同步逐项变更及冲突，随批次清理';
COMMENT ON COLUMN __SCHEMA__.admin_identity_sync_item.tenant_id IS '可信租户上下文，显式查询条件与强制 RLS 同时生效';
ALTER TABLE __SCHEMA__.admin_identity_sync_item ENABLE ROW LEVEL SECURITY;
ALTER TABLE __SCHEMA__.admin_identity_sync_item FORCE ROW LEVEL SECURITY;
DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_policies WHERE schemaname='__SCHEMA_NAME__' AND tablename='admin_identity_sync_item' AND policyname='tenant_isolation_admin_identity_sync_item') THEN
 CREATE POLICY tenant_isolation_admin_identity_sync_item ON __SCHEMA__.admin_identity_sync_item USING(tenant_id=current_setting('app.tenant_id',true)) WITH CHECK(tenant_id=current_setting('app.tenant_id',true));
END IF; END $$;
GRANT SELECT,INSERT,UPDATE,DELETE ON __SCHEMA__.admin_identity_sync_item TO vogo_app;

CREATE TABLE IF NOT EXISTS __SCHEMA__.admin_identity_ticket (
 id bigint PRIMARY KEY,
 tenant_id varchar(32) NOT NULL,
 source_id bigint NOT NULL,
source_version bigint NOT NULL,
state_hash varchar(64) NOT NULL,
browser_hash varchar(64) NOT NULL,
expires_at timestamptz NOT NULL,
created_at timestamptz NOT NULL DEFAULT now(),
UNIQUE(tenant_id,state_hash)
);
COMMENT ON TABLE __SCHEMA__.admin_identity_ticket IS '一次性浏览器绑定的企业 OAuth state，仅保存哈希';
COMMENT ON COLUMN __SCHEMA__.admin_identity_ticket.tenant_id IS '可信租户上下文，显式查询条件与强制 RLS 同时生效';
ALTER TABLE __SCHEMA__.admin_identity_ticket ENABLE ROW LEVEL SECURITY;
ALTER TABLE __SCHEMA__.admin_identity_ticket FORCE ROW LEVEL SECURITY;
DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_policies WHERE schemaname='__SCHEMA_NAME__' AND tablename='admin_identity_ticket' AND policyname='tenant_isolation_admin_identity_ticket') THEN
 CREATE POLICY tenant_isolation_admin_identity_ticket ON __SCHEMA__.admin_identity_ticket USING(tenant_id=current_setting('app.tenant_id',true)) WITH CHECK(tenant_id=current_setting('app.tenant_id',true));
END IF; END $$;
GRANT SELECT,INSERT,UPDATE,DELETE ON __SCHEMA__.admin_identity_ticket TO vogo_app;

CREATE UNIQUE INDEX IF NOT EXISTS uk_identity_active_binding ON __SCHEMA__.admin_external_identity(tenant_id,user_id) WHERE user_id IS NOT NULL AND status <> 'revoked';
CREATE INDEX IF NOT EXISTS idx_identity_freshness ON __SCHEMA__.admin_external_identity(tenant_id,source_id,status,valid_until);
CREATE INDEX IF NOT EXISTS idx_identity_grants_user ON __SCHEMA__.admin_identity_role_grant(tenant_id,user_id,role_id);
CREATE INDEX IF NOT EXISTS idx_identity_run_status ON __SCHEMA__.admin_identity_sync_run(tenant_id,status,created_at,id);
CREATE INDEX IF NOT EXISTS idx_identity_ticket_expiry ON __SCHEMA__.admin_identity_ticket(tenant_id,expires_at,id);
CREATE INDEX IF NOT EXISTS idx_identity_source_due ON __SCHEMA__.admin_identity_source(tenant_id,status,next_sync_at);
CREATE UNIQUE INDEX IF NOT EXISTS uk_identity_collecting ON __SCHEMA__.admin_identity_sync_run(tenant_id,source_id) WHERE status IN ('queued','running');
COMMENT ON COLUMN __SCHEMA__.admin_external_identity.user_id IS '有效绑定为同租户强关系；撤销后允许账号硬删除并置空，禁止同步自动重新准入';
COMMENT ON COLUMN __SCHEMA__.admin_external_identity.external_id IS '来源内稳定身份标识，覆盖撤销记录的唯一性阻止已删除用户被同步重建';
COMMENT ON COLUMN __SCHEMA__.admin_identity_mapping.role_id IS '同租户有效非内置角色；映射保存时校验授权边界，目标失效时授权失效';
COMMENT ON COLUMN __SCHEMA__.admin_identity_org_unit.dept_id IS '同租户生成部门的强关系，源部门失联只标记缺失，业务部门保留历史';
COMMENT ON COLUMN __SCHEMA__.admin_identity_source.settings IS '使用租户、来源 ID 与用途绑定的加密配置；禁止明文存储服务凭证';
COMMENT ON COLUMN __SCHEMA__.admin_identity_sync_run.snapshot IS '只用于有期限的同步执行预览的加密目录快照，不包含用户密码';
COMMENT ON COLUMN __SCHEMA__.admin_identity_sync_item.run_id IS '同租户同步批次强关系，随批次保留 30 天并分批清理';

ALTER TABLE __SCHEMA__.admin_dept ALTER COLUMN tree_path TYPE text;
CREATE INDEX IF NOT EXISTS identity_run_retention_idx ON __SCHEMA__.admin_identity_sync_run(tenant_id,created_at,id) WHERE status IN ('applied','failed');

COMMENT ON COLUMN __SCHEMA__.admin_identity_source.name IS '显示名称';
COMMENT ON COLUMN __SCHEMA__.admin_identity_source.kind IS 'ldap、wecom、feishu、lark、dingtalk';
COMMENT ON COLUMN __SCHEMA__.admin_identity_source.status IS '业务状态，不等同本地后台账号启停状态';
COMMENT ON COLUMN __SCHEMA__.admin_identity_source.version IS '乐观配置版本；修改后旧身份验证失效';
COMMENT ON COLUMN __SCHEMA__.admin_identity_source.auto_create IS '允许准入成功后建号；必须配置准入范围和角色映射';
COMMENT ON COLUMN __SCHEMA__.admin_identity_source.sync_interval IS '配置的全量同步间隔秒数；有效间隔不大于状态有效期的一半';
COMMENT ON COLUMN __SCHEMA__.admin_identity_source.stale_seconds IS '目录身份验证结果最大有效秒数';
COMMENT ON COLUMN __SCHEMA__.admin_identity_source.max_revoke_percent IS '自动同步允许的撤销比例，超过阈值需人工核对';
COMMENT ON COLUMN __SCHEMA__.admin_identity_source.root_dept_id IS '来源独立根部门；0 表示尚未同步生成';
COMMENT ON COLUMN __SCHEMA__.admin_identity_source.next_sync_at IS '下一次目录检查时间';
COMMENT ON COLUMN __SCHEMA__.admin_identity_source.last_sync_at IS '最近成功应用完整快照的时间';
COMMENT ON COLUMN __SCHEMA__.admin_identity_source.last_error IS '脱敏后的最近同步错误';
COMMENT ON COLUMN __SCHEMA__.admin_identity_source.created_by IS '同租户后台创建人；历史审计引用';
COMMENT ON COLUMN __SCHEMA__.admin_identity_source.updated_by IS '同租户后台最后修改人；历史审计引用';
COMMENT ON COLUMN __SCHEMA__.admin_identity_source.created_at IS '创建时间';
COMMENT ON COLUMN __SCHEMA__.admin_identity_source.updated_at IS '更新时间';
COMMENT ON COLUMN __SCHEMA__.admin_external_identity.source_id IS '同租户 admin_identity_source.id；身份源仅停用不硬删除';
COMMENT ON COLUMN __SCHEMA__.admin_external_identity.username IS '目录登录名称快照；不是绑定标识';
COMMENT ON COLUMN __SCHEMA__.admin_external_identity.display_name IS '目录姓名快照';
COMMENT ON COLUMN __SCHEMA__.admin_external_identity.status IS '业务状态，不等同本地后台账号启停状态';
COMMENT ON COLUMN __SCHEMA__.admin_external_identity.verified_at IS '最近成功确认准入的时间';
COMMENT ON COLUMN __SCHEMA__.admin_external_identity.valid_until IS '目录身份状态验证结果截止时间';
COMMENT ON COLUMN __SCHEMA__.admin_external_identity.source_version IS '本次身份验证或同步绑定的来源配置版本';
COMMENT ON COLUMN __SCHEMA__.admin_external_identity.snapshot IS '同步预览密文或最小身份资料；不存储用户密码';
COMMENT ON COLUMN __SCHEMA__.admin_external_identity.reason IS '脱敏后的冲突或状态原因';
COMMENT ON COLUMN __SCHEMA__.admin_external_identity.delete_batch_id IS '可选本地删除审计批次；不用于自动恢复身份';
COMMENT ON COLUMN __SCHEMA__.admin_external_identity.created_at IS '创建时间';
COMMENT ON COLUMN __SCHEMA__.admin_external_identity.updated_at IS '更新时间';
COMMENT ON COLUMN __SCHEMA__.admin_identity_org_unit.source_id IS '同租户 admin_identity_source.id；身份源仅停用不硬删除';
COMMENT ON COLUMN __SCHEMA__.admin_identity_org_unit.external_id IS '来源内稳定对象 ID，改名移动不改变绑定';
COMMENT ON COLUMN __SCHEMA__.admin_identity_org_unit.parent_external_id IS '来源组织父 ID；空值为导入根';
COMMENT ON COLUMN __SCHEMA__.admin_identity_org_unit.status IS '业务状态，不等同本地后台账号启停状态';
COMMENT ON COLUMN __SCHEMA__.admin_identity_org_unit.updated_at IS '更新时间';
COMMENT ON COLUMN __SCHEMA__.admin_identity_mapping.source_id IS '同租户 admin_identity_source.id；身份源仅停用不硬删除';
COMMENT ON COLUMN __SCHEMA__.admin_identity_mapping.external_group IS '直接组 DN、dept:组织ID 或 * 默认映射';
COMMENT ON COLUMN __SCHEMA__.admin_identity_mapping.created_at IS '创建时间';
COMMENT ON COLUMN __SCHEMA__.admin_identity_role_grant.source_id IS '同租户 admin_identity_source.id；身份源仅停用不硬删除';
COMMENT ON COLUMN __SCHEMA__.admin_identity_role_grant.identity_id IS '同租户、同来源 admin_external_identity.id';
COMMENT ON COLUMN __SCHEMA__.admin_identity_role_grant.mapping_id IS '同租户、同来源 admin_identity_mapping.id';
COMMENT ON COLUMN __SCHEMA__.admin_identity_role_grant.user_id IS '同租户后台用户强关系；撤销身份或删除账号时清理该派生授权';
COMMENT ON COLUMN __SCHEMA__.admin_identity_role_grant.role_id IS '同租户非内置角色，始终复验有效性';
COMMENT ON COLUMN __SCHEMA__.admin_identity_role_grant.created_at IS '创建时间';
COMMENT ON COLUMN __SCHEMA__.admin_identity_sync_run.source_id IS '同租户 admin_identity_source.id；身份源仅停用不硬删除';
COMMENT ON COLUMN __SCHEMA__.admin_identity_sync_run.source_version IS '本次身份验证或同步绑定的来源配置版本';
COMMENT ON COLUMN __SCHEMA__.admin_identity_sync_run.mode IS 'preview 手动预览或 scheduled 自动检查';
COMMENT ON COLUMN __SCHEMA__.admin_identity_sync_run.status IS '业务状态，不等同本地后台账号启停状态';
COMMENT ON COLUMN __SCHEMA__.admin_identity_sync_run.actor_id IS '发起同步的后台用户；系统调度为 0';
COMMENT ON COLUMN __SCHEMA__.admin_identity_sync_run.lease_until IS '运行租约截止；中断读取不可应用';
COMMENT ON COLUMN __SCHEMA__.admin_identity_sync_run.summary IS '同步对象数量和撤销规模汇总';
COMMENT ON COLUMN __SCHEMA__.admin_identity_sync_run.error_message IS '安全的批次失败原因，不含上游密钥或响应正文';
COMMENT ON COLUMN __SCHEMA__.admin_identity_sync_run.created_at IS '创建时间';
COMMENT ON COLUMN __SCHEMA__.admin_identity_sync_run.finished_at IS '读取或应用完成时间';
COMMENT ON COLUMN __SCHEMA__.admin_identity_sync_item.object_type IS 'user 后台账号或 department 部门';
COMMENT ON COLUMN __SCHEMA__.admin_identity_sync_item.external_id IS '来源内稳定对象 ID，改名移动不改变绑定';
COMMENT ON COLUMN __SCHEMA__.admin_identity_sync_item.name IS '显示名称';
COMMENT ON COLUMN __SCHEMA__.admin_identity_sync_item.action IS 'create、update、revoke、conflict、skip';
COMMENT ON COLUMN __SCHEMA__.admin_identity_sync_item.reason IS '脱敏后的冲突或状态原因';
COMMENT ON COLUMN __SCHEMA__.admin_identity_sync_item.created_at IS '创建时间';
COMMENT ON COLUMN __SCHEMA__.admin_identity_ticket.source_id IS '同租户 admin_identity_source.id；身份源仅停用不硬删除';
COMMENT ON COLUMN __SCHEMA__.admin_identity_ticket.source_version IS '本次身份验证或同步绑定的来源配置版本';
COMMENT ON COLUMN __SCHEMA__.admin_identity_ticket.state_hash IS 'OAuth 随机 state 的 SHA-256 摘要';
COMMENT ON COLUMN __SCHEMA__.admin_identity_ticket.browser_hash IS 'HttpOnly 浏览器 nonce 的 SHA-256 摘要';
COMMENT ON COLUMN __SCHEMA__.admin_identity_ticket.expires_at IS 'OAuth challenge 截止时间，五分钟后失效';
COMMENT ON COLUMN __SCHEMA__.admin_identity_ticket.created_at IS '创建时间';

INSERT INTO __SCHEMA__.admin_menu(id,tenant_id,pid,level,tree_path,name,title,path,component,icon,type,auth_code,status,sort)
SELECT 2200,'default',200,2,'0/200/','IdentitySourceManagement','身份源管理','/system/identity-source','#/views/system/identity-source/index.vue','lucide:network',2,'',1,16
WHERE EXISTS(SELECT 1 FROM __SCHEMA__.admin_menu WHERE tenant_id='default' AND id=200 AND deleted_at IS NULL)
AND NOT EXISTS(SELECT 1 FROM __SCHEMA__.admin_menu WHERE tenant_id='default' AND name='IdentitySourceManagement' AND deleted_at IS NULL);
INSERT INTO __SCHEMA__.admin_menu(id,tenant_id,pid,level,tree_path,name,title,type,auth_code,status,sort) SELECT 22001,'default',2200,3,'0/200/2200/','IdentitySourceList','查询身份源',3,'system:identity-source:list',1,1 WHERE EXISTS(SELECT 1 FROM __SCHEMA__.admin_menu WHERE tenant_id='default' AND id=2200) AND NOT EXISTS(SELECT 1 FROM __SCHEMA__.admin_menu WHERE tenant_id='default' AND auth_code='system:identity-source:list' AND deleted_at IS NULL);
INSERT INTO __SCHEMA__.admin_menu(id,tenant_id,pid,level,tree_path,name,title,type,auth_code,status,sort) SELECT 22002,'default',2200,3,'0/200/2200/','IdentitySourceManage','管理身份源连接',3,'system:identity-source:manage',1,2 WHERE EXISTS(SELECT 1 FROM __SCHEMA__.admin_menu WHERE tenant_id='default' AND id=2200) AND NOT EXISTS(SELECT 1 FROM __SCHEMA__.admin_menu WHERE tenant_id='default' AND auth_code='system:identity-source:manage' AND deleted_at IS NULL);
INSERT INTO __SCHEMA__.admin_menu(id,tenant_id,pid,level,tree_path,name,title,type,auth_code,status,sort) SELECT 22003,'default',2200,3,'0/200/2200/','IdentitySourceMapping','配置身份准入与角色映射',3,'system:identity-source:mapping',1,3 WHERE EXISTS(SELECT 1 FROM __SCHEMA__.admin_menu WHERE tenant_id='default' AND id=2200) AND NOT EXISTS(SELECT 1 FROM __SCHEMA__.admin_menu WHERE tenant_id='default' AND auth_code='system:identity-source:mapping' AND deleted_at IS NULL);
INSERT INTO __SCHEMA__.admin_menu(id,tenant_id,pid,level,tree_path,name,title,type,auth_code,status,sort) SELECT 22004,'default',2200,3,'0/200/2200/','IdentitySourceTest','测试身份源',3,'system:identity-source:test',1,4 WHERE EXISTS(SELECT 1 FROM __SCHEMA__.admin_menu WHERE tenant_id='default' AND id=2200) AND NOT EXISTS(SELECT 1 FROM __SCHEMA__.admin_menu WHERE tenant_id='default' AND auth_code='system:identity-source:test' AND deleted_at IS NULL);
INSERT INTO __SCHEMA__.admin_menu(id,tenant_id,pid,level,tree_path,name,title,type,auth_code,status,sort) SELECT 22005,'default',2200,3,'0/200/2200/','IdentitySourceSync','同步组织与账号',3,'system:identity-source:sync',1,5 WHERE EXISTS(SELECT 1 FROM __SCHEMA__.admin_menu WHERE tenant_id='default' AND id=2200) AND NOT EXISTS(SELECT 1 FROM __SCHEMA__.admin_menu WHERE tenant_id='default' AND auth_code='system:identity-source:sync' AND deleted_at IS NULL);
INSERT INTO __SCHEMA__.admin_menu(id,tenant_id,pid,level,tree_path,name,title,type,auth_code,status,sort) SELECT 22006,'default',2200,3,'0/200/2200/','IdentitySourceBind','绑定与撤销企业账号',3,'system:identity-source:bind',1,6 WHERE EXISTS(SELECT 1 FROM __SCHEMA__.admin_menu WHERE tenant_id='default' AND id=2200) AND NOT EXISTS(SELECT 1 FROM __SCHEMA__.admin_menu WHERE tenant_id='default' AND auth_code='system:identity-source:bind' AND deleted_at IS NULL);
INSERT INTO __SCHEMA__.admin_role_menu(id,tenant_id,role_id,menu_id,created_at) SELECT 22000000+m.id,'default',r.id,m.id,NOW() FROM __SCHEMA__.admin_menu m JOIN __SCHEMA__.admin_role r ON r.tenant_id='default' AND r.code='superadmin' AND r.deleted_at IS NULL WHERE m.tenant_id='default' AND (m.id=2200 OR m.auth_code LIKE 'system:identity-source:%') AND NOT EXISTS(SELECT 1 FROM __SCHEMA__.admin_role_menu rm WHERE rm.tenant_id='default' AND rm.role_id=r.id AND rm.menu_id=m.id AND rm.deleted_at IS NULL);

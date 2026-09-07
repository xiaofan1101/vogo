-- Apply once per existing tenant schema. DDL is explicit maintenance, never startup.
-- Global lookup only; no secrets or business payloads are stored here.
CREATE TABLE IF NOT EXISTS public.open_api_access_locator (
    key_id varchar(64) PRIMARY KEY,
    kind varchar(16) NOT NULL CHECK (kind IN ('token','public')),
    tenant_id varchar(64) NOT NULL,
    record_id bigint NOT NULL,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (tenant_id, kind, record_id)
);
COMMENT ON TABLE public.open_api_access_locator IS '开放接口定位；与对应租户 Token 或注册记录事务同步，孤儿拒绝访问';
COMMENT ON COLUMN public.open_api_access_locator.record_id IS 'kind 指定的同租户主记录强引用；创建删除在同一事务，无外键';
GRANT SELECT, INSERT, UPDATE, DELETE ON public.open_api_access_locator TO vogo_app;
-- APIs remain closed until explicitly registered and enabled in the admin UI.
CREATE TABLE IF NOT EXISTS __SCHEMA__.open_api_group (
    id bigint PRIMARY KEY,
    tenant_id varchar(64) NOT NULL,
    code varchar(64) NOT NULL CHECK (code ~ '^[a-z][a-z0-9_-]*$'),
    name varchar(100) NOT NULL,
    name_en varchar(150) NOT NULL DEFAULT '',
    status smallint NOT NULL DEFAULT 1 CHECK (status IN (1,2)),
    sort integer NOT NULL DEFAULT 0,
    remark varchar(500) NOT NULL DEFAULT '',
    created_by bigint NOT NULL DEFAULT 0,
    updated_by bigint NOT NULL DEFAULT 0,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (tenant_id, code)
);
CREATE TABLE IF NOT EXISTS __SCHEMA__.open_api_registration (
    id bigint PRIMARY KEY,
    tenant_id varchar(64) NOT NULL,
    code varchar(128) NOT NULL,
    group_id bigint NOT NULL CHECK (group_id > 0),
    name varchar(100) NOT NULL,
    name_en varchar(150) NOT NULL DEFAULT '',
    status smallint NOT NULL DEFAULT 2 CHECK (status IN (1,2)),
    auth_mode varchar(16) NOT NULL DEFAULT 'token' CHECK (auth_mode IN ('token','public')),
    public_key varchar(64) NOT NULL,
    config_app_id bigint NOT NULL DEFAULT 0 CHECK (config_app_id >= 0),
    config_environment_id bigint NOT NULL DEFAULT 0 CHECK (config_environment_id >= 0),
    namespace_scopes jsonb NOT NULL DEFAULT '[]'::jsonb CHECK (jsonb_typeof(namespace_scopes) = 'array'),
    job_id bigint NOT NULL DEFAULT 0 CHECK (job_id >= 0),
    remark varchar(500) NOT NULL DEFAULT '',
    created_by bigint NOT NULL DEFAULT 0,
    updated_by bigint NOT NULL DEFAULT 0,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (tenant_id, code),
    UNIQUE (tenant_id, public_key)
);
CREATE INDEX IF NOT EXISTS idx_open_api_registration_group ON __SCHEMA__.open_api_registration (tenant_id, group_id);
CREATE TABLE IF NOT EXISTS __SCHEMA__.open_api_token (
    id bigint PRIMARY KEY,
    tenant_id varchar(64) NOT NULL,
    name varchar(100) NOT NULL,
    token_key varchar(64) NOT NULL,
    secret_hash varchar(64) NOT NULL,
    role_id bigint NOT NULL CHECK (role_id > 0),
    status smallint NOT NULL DEFAULT 1 CHECK (status IN (1,2)),
    expires_at timestamptz,
    last_used_at timestamptz,
    config_app_id bigint NOT NULL DEFAULT 0 CHECK (config_app_id >= 0),
    config_environment_id bigint NOT NULL DEFAULT 0 CHECK (config_environment_id >= 0),
    namespace_scopes jsonb NOT NULL DEFAULT '[]'::jsonb CHECK (jsonb_typeof(namespace_scopes) = 'array'),
    job_id bigint NOT NULL DEFAULT 0 CHECK (job_id >= 0),
    remark varchar(500) NOT NULL DEFAULT '',
    created_by bigint NOT NULL DEFAULT 0,
    updated_by bigint NOT NULL DEFAULT 0,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (tenant_id, token_key)
);
CREATE INDEX IF NOT EXISTS idx_open_api_token_list ON __SCHEMA__.open_api_token (tenant_id, created_at DESC, id DESC);
CREATE INDEX IF NOT EXISTS idx_open_api_token_role ON __SCHEMA__.open_api_token (tenant_id, role_id);
COMMENT ON TABLE __SCHEMA__.open_api_group IS '开放 API 业务分组；仍被注册接口引用时禁止删除';
COMMENT ON TABLE __SCHEMA__.open_api_registration IS '本租户开放接口发布记录；未注册或停用时默认拒绝调用';
COMMENT ON TABLE __SCHEMA__.open_api_token IS '统一 API Token；明文仅签发时展示，停用和轮换实时生效';
COMMENT ON COLUMN __SCHEMA__.open_api_registration.group_id IS '同租户分组强关系，事务内校验并锁定分组；禁止删除仍有接口的分组';
COMMENT ON COLUMN __SCHEMA__.open_api_token.role_id IS '同租户可撤销权限引用；角色失效或失联立即拒绝调用';
COMMENT ON COLUMN __SCHEMA__.open_api_token.secret_hash IS '高熵随机 Token 的 SHA-256 摘要，禁止向接口返回';
COMMENT ON COLUMN __SCHEMA__.open_api_registration.public_key IS '公开地址选择器，不是凭证；仅公开并启用时允许使用';
ALTER TABLE __SCHEMA__.open_api_group ENABLE ROW LEVEL SECURITY;
ALTER TABLE __SCHEMA__.open_api_group FORCE ROW LEVEL SECURITY;
DO $policy$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_policy WHERE polrelid='__SCHEMA__.open_api_group'::regclass AND polname='tenant_isolation_open_api_group') THEN CREATE POLICY tenant_isolation_open_api_group ON __SCHEMA__.open_api_group USING (tenant_id = current_setting('app.tenant_id', true))
    WITH CHECK (tenant_id = current_setting('app.tenant_id', true)); END IF; END $policy$;
COMMENT ON COLUMN __SCHEMA__.open_api_group.created_by IS '操作人弱引用；允许系统值 0 或人员删除后失联';
COMMENT ON COLUMN __SCHEMA__.open_api_group.updated_by IS '最后操作人弱引用；允许系统值 0 或人员删除后失联';
GRANT SELECT, INSERT, UPDATE, DELETE ON __SCHEMA__.open_api_group TO vogo_app;
ALTER TABLE __SCHEMA__.open_api_registration ENABLE ROW LEVEL SECURITY;
ALTER TABLE __SCHEMA__.open_api_registration FORCE ROW LEVEL SECURITY;
DO $policy$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_policy WHERE polrelid='__SCHEMA__.open_api_registration'::regclass AND polname='tenant_isolation_open_api_registration') THEN CREATE POLICY tenant_isolation_open_api_registration ON __SCHEMA__.open_api_registration USING (tenant_id = current_setting('app.tenant_id', true))
    WITH CHECK (tenant_id = current_setting('app.tenant_id', true)); END IF; END $policy$;
COMMENT ON COLUMN __SCHEMA__.open_api_registration.created_by IS '操作人弱引用；允许系统值 0 或人员删除后失联';
COMMENT ON COLUMN __SCHEMA__.open_api_registration.updated_by IS '最后操作人弱引用；允许系统值 0 或人员删除后失联';
GRANT SELECT, INSERT, UPDATE, DELETE ON __SCHEMA__.open_api_registration TO vogo_app;
ALTER TABLE __SCHEMA__.open_api_token ENABLE ROW LEVEL SECURITY;
ALTER TABLE __SCHEMA__.open_api_token FORCE ROW LEVEL SECURITY;
DO $policy$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_policy WHERE polrelid='__SCHEMA__.open_api_token'::regclass AND polname='tenant_isolation_open_api_token') THEN CREATE POLICY tenant_isolation_open_api_token ON __SCHEMA__.open_api_token USING (tenant_id = current_setting('app.tenant_id', true))
    WITH CHECK (tenant_id = current_setting('app.tenant_id', true)); END IF; END $policy$;
COMMENT ON COLUMN __SCHEMA__.open_api_token.created_by IS '操作人弱引用；允许系统值 0 或人员删除后失联';
COMMENT ON COLUMN __SCHEMA__.open_api_token.updated_by IS '最后操作人弱引用；允许系统值 0 或人员删除后失联';
GRANT SELECT, INSERT, UPDATE, DELETE ON __SCHEMA__.open_api_token TO vogo_app;
COMMENT ON COLUMN __SCHEMA__.open_api_registration.config_app_id IS '同租户配置应用权限引用；0 表示未配置，失效或失联拒绝访问';
COMMENT ON COLUMN __SCHEMA__.open_api_registration.config_environment_id IS '同租户配置环境权限引用，必须属于配置应用；失效或失联拒绝访问';
COMMENT ON COLUMN __SCHEMA__.open_api_registration.namespace_scopes IS '配置命名空间访问策略白名单；公开模式必须显式列出名称，不允许通配';
COMMENT ON COLUMN __SCHEMA__.open_api_registration.job_id IS '同租户任务权限引用；0 表示未配置，失效或失联拒绝执行';
COMMENT ON COLUMN __SCHEMA__.open_api_token.config_app_id IS '同租户配置应用权限引用；0 表示未配置，失效或失联拒绝访问';
COMMENT ON COLUMN __SCHEMA__.open_api_token.config_environment_id IS '同租户配置环境权限引用，必须属于配置应用；失效或失联拒绝访问';
COMMENT ON COLUMN __SCHEMA__.open_api_token.namespace_scopes IS '配置命名空间访问策略白名单；公开模式必须显式列出名称，不允许通配';
COMMENT ON COLUMN __SCHEMA__.open_api_token.job_id IS '同租户任务权限引用；0 表示未配置，失效或失联拒绝执行';
INSERT INTO __SCHEMA__.admin_menu (id,tenant_id,pid,level,tree_path,name,title,path,component,icon,type,auth_code,status,sort) VALUES
(1800,'default',0,1,'0/','APIManagement','API 管理','/api-management','','lucide:plug-zap',1,'',1,10),
(1801,'default',1800,2,'0/1800/','APIRegistry','接口注册','/api-management/apis','#/views/api-management/index.vue','lucide:code-xml',2,'open-api:api:list',1,1),
(1802,'default',1800,2,'0/1800/','APIGroups','API 分组','/api-management/groups','#/views/api-management/index.vue','lucide:folders',2,'open-api:group:list',1,2),
(1803,'default',1800,2,'0/1800/','APITokens','API Token','/api-management/tokens','#/views/api-management/index.vue','lucide:key-round',2,'open-api:token:list',1,3),
(18011,'default',1801,3,'0/1800/1801/','APIManage','管理接口','','','',3,'open-api:api:manage',1,1),
(18012,'default',1801,3,'0/1800/1801/','APIPublish','发布公开接口','','','',3,'open-api:api:publish',1,2),
(18021,'default',1802,3,'0/1800/1802/','APIGroupManage','管理 API 分组','','','',3,'open-api:group:manage',1,1),
(18031,'default',1803,3,'0/1800/1803/','APITokenManage','管理 API Token','','','',3,'open-api:token:manage',1,1)
ON CONFLICT DO NOTHING;
INSERT INTO __SCHEMA__.admin_role_menu (id,tenant_id,role_id,menu_id,created_at)
SELECT 1800000+m.id, 'default', r.id, m.id, CURRENT_TIMESTAMP FROM __SCHEMA__.admin_menu m JOIN __SCHEMA__.admin_role r ON r.tenant_id='default' AND r.code='superadmin' AND r.deleted_at IS NULL WHERE m.tenant_id='default' AND m.id IN (1800,1801,1802,1803,18011,18012,18021,18031) ON CONFLICT DO NOTHING;

INSERT INTO __SCHEMA__.admin_menu (id,tenant_id,pid,level,tree_path,name,title,type,auth_code,status,sort) VALUES (18010,'default',1801,3,'0/1800/1801/','APIList','查询接口',3,'open-api:api:list',1,0) ON CONFLICT DO NOTHING;
INSERT INTO __SCHEMA__.admin_role_menu (id,tenant_id,role_id,menu_id,created_at) SELECT 1818010,'default',id,18010,CURRENT_TIMESTAMP FROM __SCHEMA__.admin_role WHERE tenant_id='default' AND code='superadmin' AND deleted_at IS NULL ON CONFLICT DO NOTHING;

INSERT INTO __SCHEMA__.admin_menu (id,tenant_id,pid,level,tree_path,name,title,type,auth_code,status,sort) VALUES (18020,'default',1802,3,'0/1800/1802/','APIGroupList','查询 API 分组',3,'open-api:group:list',1,0) ON CONFLICT DO NOTHING;
INSERT INTO __SCHEMA__.admin_role_menu (id,tenant_id,role_id,menu_id,created_at) SELECT 1818020,'default',id,18020,CURRENT_TIMESTAMP FROM __SCHEMA__.admin_role WHERE tenant_id='default' AND code='superadmin' AND deleted_at IS NULL ON CONFLICT DO NOTHING;

INSERT INTO __SCHEMA__.admin_menu (id,tenant_id,pid,level,tree_path,name,title,type,auth_code,status,sort) VALUES (18030,'default',1803,3,'0/1800/1803/','APITokenList','查询 API Token',3,'open-api:token:list',1,0) ON CONFLICT DO NOTHING;
INSERT INTO __SCHEMA__.admin_role_menu (id,tenant_id,role_id,menu_id,created_at) SELECT 1818030,'default',id,18030,CURRENT_TIMESTAMP FROM __SCHEMA__.admin_role WHERE tenant_id='default' AND code='superadmin' AND deleted_at IS NULL ON CONFLICT DO NOTHING;

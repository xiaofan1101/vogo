-- 统一租户会员、CMS 和运维菜单

CREATE TABLE IF NOT EXISTS shared.tenant_member_level (
    id          BIGINT PRIMARY KEY,
    tenant_id   VARCHAR(32) NOT NULL DEFAULT 'default',
    name        VARCHAR(100) NOT NULL,
    code        VARCHAR(64) NOT NULL,
    points_min  BIGINT NOT NULL DEFAULT 0,
    discount    NUMERIC(5,2) NOT NULL DEFAULT 1.00,
    status      SMALLINT NOT NULL DEFAULT 1,
    sort        INT NOT NULL DEFAULT 0,
    remark      TEXT NOT NULL DEFAULT '',
    created_by  BIGINT,
    updated_by  BIGINT,
    deleted_by  BIGINT,
    created_at  TIMESTAMPTZ DEFAULT NOW(),
    updated_at  TIMESTAMPTZ DEFAULT NOW(),
    deleted_at  TIMESTAMPTZ
);

CREATE UNIQUE INDEX IF NOT EXISTS uk_tenant_member_level_code ON shared.tenant_member_level (tenant_id, code) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_tenant_member_level_tenant ON shared.tenant_member_level (tenant_id);
ALTER TABLE shared.tenant_member_level ENABLE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS tenant_isolation_tenant_member_level ON shared.tenant_member_level;
CREATE POLICY tenant_isolation_tenant_member_level ON shared.tenant_member_level USING (tenant_id = current_setting('app.tenant_id', true)::VARCHAR);
ALTER TABLE shared.tenant_member_level FORCE ROW LEVEL SECURITY;
COMMENT ON TABLE shared.tenant_member_level IS '租户会员等级表';

CREATE TABLE IF NOT EXISTS shared.tenant_member (
    id          BIGINT PRIMARY KEY,
    tenant_id   VARCHAR(32) NOT NULL DEFAULT 'default',
    username    VARCHAR(100) NOT NULL,
    phone       VARCHAR(32) NOT NULL DEFAULT '',
    email       VARCHAR(160) NOT NULL DEFAULT '',
    password    VARCHAR(255) NOT NULL,
    nickname    VARCHAR(100) NOT NULL DEFAULT '',
    avatar      VARCHAR(512) NOT NULL DEFAULT '',
    gender      SMALLINT NOT NULL DEFAULT 0,
    level_id    BIGINT,
    points      BIGINT NOT NULL DEFAULT 0,
    status      SMALLINT NOT NULL DEFAULT 1,
    last_login_at TIMESTAMPTZ,
    remark      TEXT NOT NULL DEFAULT '',
    created_by  BIGINT,
    updated_by  BIGINT,
    deleted_by  BIGINT,
    created_at  TIMESTAMPTZ DEFAULT NOW(),
    updated_at  TIMESTAMPTZ DEFAULT NOW(),
    deleted_at  TIMESTAMPTZ
);

CREATE UNIQUE INDEX IF NOT EXISTS uk_tenant_member_username ON shared.tenant_member (tenant_id, LOWER(username)) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS uk_tenant_member_phone ON shared.tenant_member (tenant_id, phone) WHERE deleted_at IS NULL AND phone <> '';
CREATE UNIQUE INDEX IF NOT EXISTS uk_tenant_member_email ON shared.tenant_member (tenant_id, LOWER(email)) WHERE deleted_at IS NULL AND email <> '';
CREATE INDEX IF NOT EXISTS idx_tenant_member_tenant ON shared.tenant_member (tenant_id);
CREATE INDEX IF NOT EXISTS idx_tenant_member_status ON shared.tenant_member (status);
ALTER TABLE shared.tenant_member ENABLE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS tenant_isolation_tenant_member ON shared.tenant_member;
CREATE POLICY tenant_isolation_tenant_member ON shared.tenant_member USING (tenant_id = current_setting('app.tenant_id', true)::VARCHAR);
ALTER TABLE shared.tenant_member FORCE ROW LEVEL SECURITY;
COMMENT ON TABLE shared.tenant_member IS '租户业务会员表';

CREATE TABLE IF NOT EXISTS shared.tenant_member_points_log (
    id          BIGINT PRIMARY KEY,
    tenant_id   VARCHAR(32) NOT NULL DEFAULT 'default',
    member_id   BIGINT NOT NULL,
    change_type VARCHAR(32) NOT NULL DEFAULT 'adjust',
    points      BIGINT NOT NULL,
    balance     BIGINT NOT NULL,
    reason      VARCHAR(255) NOT NULL DEFAULT '',
    created_by  BIGINT,
    created_at  TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_tenant_member_points_log_tenant ON shared.tenant_member_points_log (tenant_id);
CREATE INDEX IF NOT EXISTS idx_tenant_member_points_log_member ON shared.tenant_member_points_log (member_id);
ALTER TABLE shared.tenant_member_points_log ENABLE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS tenant_isolation_tenant_member_points_log ON shared.tenant_member_points_log;
CREATE POLICY tenant_isolation_tenant_member_points_log ON shared.tenant_member_points_log USING (tenant_id = current_setting('app.tenant_id', true)::VARCHAR);
ALTER TABLE shared.tenant_member_points_log FORCE ROW LEVEL SECURITY;
COMMENT ON TABLE shared.tenant_member_points_log IS '租户会员积分流水表';

CREATE TABLE IF NOT EXISTS shared.tenant_member_login_log (
    id          BIGINT PRIMARY KEY,
    tenant_id   VARCHAR(32) NOT NULL DEFAULT 'default',
    member_id   BIGINT,
    username    VARCHAR(100) NOT NULL DEFAULT '',
    ip          VARCHAR(64) NOT NULL DEFAULT '',
    user_agent  TEXT NOT NULL DEFAULT '',
    success     BOOLEAN NOT NULL DEFAULT FALSE,
    message     VARCHAR(255) NOT NULL DEFAULT '',
    created_at  TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_tenant_member_login_log_tenant ON shared.tenant_member_login_log (tenant_id);
CREATE INDEX IF NOT EXISTS idx_tenant_member_login_log_created ON shared.tenant_member_login_log (created_at);
ALTER TABLE shared.tenant_member_login_log ENABLE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS tenant_isolation_tenant_member_login_log ON shared.tenant_member_login_log;
CREATE POLICY tenant_isolation_tenant_member_login_log ON shared.tenant_member_login_log USING (tenant_id = current_setting('app.tenant_id', true)::VARCHAR);
ALTER TABLE shared.tenant_member_login_log FORCE ROW LEVEL SECURITY;
COMMENT ON TABLE shared.tenant_member_login_log IS '租户会员登录日志表';

CREATE TABLE IF NOT EXISTS shared.cms_category (
    id          BIGINT PRIMARY KEY,
    tenant_id   VARCHAR(32) NOT NULL DEFAULT 'default',
    pid         BIGINT NOT NULL DEFAULT 0,
    name        VARCHAR(100) NOT NULL,
    slug        VARCHAR(120) NOT NULL,
    type        VARCHAR(32) NOT NULL DEFAULT 'article',
    status      SMALLINT NOT NULL DEFAULT 1,
    sort        INT NOT NULL DEFAULT 0,
    remark      TEXT NOT NULL DEFAULT '',
    created_by  BIGINT,
    updated_by  BIGINT,
    deleted_by  BIGINT,
    created_at  TIMESTAMPTZ DEFAULT NOW(),
    updated_at  TIMESTAMPTZ DEFAULT NOW(),
    deleted_at  TIMESTAMPTZ
);

CREATE UNIQUE INDEX IF NOT EXISTS uk_cms_category_slug ON shared.cms_category (tenant_id, slug) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_cms_category_tenant ON shared.cms_category (tenant_id);
ALTER TABLE shared.cms_category ENABLE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS tenant_isolation_cms_category ON shared.cms_category;
CREATE POLICY tenant_isolation_cms_category ON shared.cms_category USING (tenant_id = current_setting('app.tenant_id', true)::VARCHAR);
ALTER TABLE shared.cms_category FORCE ROW LEVEL SECURITY;
COMMENT ON TABLE shared.cms_category IS 'CMS 内容分类表';

CREATE TABLE IF NOT EXISTS shared.cms_article (
    id          BIGINT PRIMARY KEY,
    tenant_id   VARCHAR(32) NOT NULL DEFAULT 'default',
    category_id BIGINT NOT NULL DEFAULT 0,
    title       VARCHAR(200) NOT NULL,
    slug        VARCHAR(220) NOT NULL,
    summary     VARCHAR(500) NOT NULL DEFAULT '',
    content     TEXT NOT NULL DEFAULT '',
    cover       VARCHAR(512) NOT NULL DEFAULT '',
    type        VARCHAR(32) NOT NULL DEFAULT 'article',
    status      SMALLINT NOT NULL DEFAULT 0,
    sort        INT NOT NULL DEFAULT 0,
    seo_title   VARCHAR(200) NOT NULL DEFAULT '',
    seo_keywords VARCHAR(255) NOT NULL DEFAULT '',
    seo_description VARCHAR(500) NOT NULL DEFAULT '',
    published_at TIMESTAMPTZ,
    created_by  BIGINT,
    updated_by  BIGINT,
    deleted_by  BIGINT,
    created_at  TIMESTAMPTZ DEFAULT NOW(),
    updated_at  TIMESTAMPTZ DEFAULT NOW(),
    deleted_at  TIMESTAMPTZ
);

CREATE UNIQUE INDEX IF NOT EXISTS uk_cms_article_slug ON shared.cms_article (tenant_id, slug) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_cms_article_tenant ON shared.cms_article (tenant_id);
CREATE INDEX IF NOT EXISTS idx_cms_article_status ON shared.cms_article (status);
ALTER TABLE shared.cms_article ENABLE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS tenant_isolation_cms_article ON shared.cms_article;
CREATE POLICY tenant_isolation_cms_article ON shared.cms_article USING (tenant_id = current_setting('app.tenant_id', true)::VARCHAR);
ALTER TABLE shared.cms_article FORCE ROW LEVEL SECURITY;
COMMENT ON TABLE shared.cms_article IS 'CMS 文章表';

CREATE TABLE IF NOT EXISTS shared.cms_page (
    id          BIGINT PRIMARY KEY,
    tenant_id   VARCHAR(32) NOT NULL DEFAULT 'default',
    title       VARCHAR(160) NOT NULL,
    slug        VARCHAR(120) NOT NULL,
    status      SMALLINT NOT NULL DEFAULT 1,
    seo_title   VARCHAR(200) NOT NULL DEFAULT '',
    seo_keywords VARCHAR(255) NOT NULL DEFAULT '',
    seo_description VARCHAR(500) NOT NULL DEFAULT '',
    created_by  BIGINT,
    updated_by  BIGINT,
    deleted_by  BIGINT,
    created_at  TIMESTAMPTZ DEFAULT NOW(),
    updated_at  TIMESTAMPTZ DEFAULT NOW(),
    deleted_at  TIMESTAMPTZ
);

CREATE UNIQUE INDEX IF NOT EXISTS uk_cms_page_slug ON shared.cms_page (tenant_id, slug) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_cms_page_tenant ON shared.cms_page (tenant_id);
ALTER TABLE shared.cms_page ENABLE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS tenant_isolation_cms_page ON shared.cms_page;
CREATE POLICY tenant_isolation_cms_page ON shared.cms_page USING (tenant_id = current_setting('app.tenant_id', true)::VARCHAR);
ALTER TABLE shared.cms_page FORCE ROW LEVEL SECURITY;
COMMENT ON TABLE shared.cms_page IS 'CMS 页面表';

CREATE TABLE IF NOT EXISTS shared.cms_block (
    id          BIGINT PRIMARY KEY,
    tenant_id   VARCHAR(32) NOT NULL DEFAULT 'default',
    page_slug   VARCHAR(120) NOT NULL DEFAULT 'home',
    code        VARCHAR(120) NOT NULL,
    title       VARCHAR(160) NOT NULL,
    subtitle    VARCHAR(255) NOT NULL DEFAULT '',
    content     TEXT NOT NULL DEFAULT '',
    image       VARCHAR(512) NOT NULL DEFAULT '',
    link_url    VARCHAR(512) NOT NULL DEFAULT '',
    extra       JSONB NOT NULL DEFAULT '{}'::jsonb,
    status      SMALLINT NOT NULL DEFAULT 1,
    sort        INT NOT NULL DEFAULT 0,
    created_by  BIGINT,
    updated_by  BIGINT,
    deleted_by  BIGINT,
    created_at  TIMESTAMPTZ DEFAULT NOW(),
    updated_at  TIMESTAMPTZ DEFAULT NOW(),
    deleted_at  TIMESTAMPTZ
);

CREATE UNIQUE INDEX IF NOT EXISTS uk_cms_block_code ON shared.cms_block (tenant_id, page_slug, code) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_cms_block_tenant ON shared.cms_block (tenant_id);
CREATE INDEX IF NOT EXISTS idx_cms_block_page ON shared.cms_block (page_slug);
ALTER TABLE shared.cms_block ENABLE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS tenant_isolation_cms_block ON shared.cms_block;
CREATE POLICY tenant_isolation_cms_block ON shared.cms_block USING (tenant_id = current_setting('app.tenant_id', true)::VARCHAR);
ALTER TABLE shared.cms_block FORCE ROW LEVEL SECURITY;
COMMENT ON TABLE shared.cms_block IS 'CMS 页面区块表';

SELECT set_config('app.tenant_id', 'default', true);

INSERT INTO shared.tenant_member_level (id, tenant_id, name, code, points_min, discount, status, sort, created_at)
VALUES (610001, 'default', '普通会员', 'normal', 0, 1.00, 1, 1, NOW())
ON CONFLICT DO NOTHING;

INSERT INTO shared.cms_page (id, tenant_id, title, slug, status, seo_title, seo_description, created_at)
VALUES (710001, 'default', '首页', 'home', 1, 'Vogo SaaS 平台', 'Vogo SaaS 多租户后台管理系统', NOW())
ON CONFLICT DO NOTHING;

INSERT INTO shared.cms_block (id, tenant_id, page_slug, code, title, subtitle, content, link_url, status, sort, created_at)
VALUES
  (720001, 'default', 'home', 'hero', 'Vogo SaaS 管理平台', '一套可租户化授权的后台、官网和会员系统', '用统一租户模型管理后台、官网内容、会员和运维能力。', '/auth/login', 1, 1, NOW()),
  (720002, 'default', 'home', 'features', '核心能力', '租户、权限、支付、CMS、会员、运维一体化', '适合快速搭建可商业化交付的 SaaS 后台。', '', 1, 2, NOW()),
  (720003, 'default', 'home', 'pricing', '灵活套餐', '按应用能力和资源配额授权给租户', '平台管理能力保留给平台租户，业务能力可授权给普通租户。', '', 1, 3, NOW())
ON CONFLICT DO NOTHING;

INSERT INTO shared.admin_menu (id, tenant_id, pid, level, tree_path, name, title, path, component, icon, type, status, sort)
VALUES
  (600, 'default', 0, 1, '0/', 'Member', '会员管理', '/member', '', 'lucide:users-round', 1, 1, 12),
  (601, 'default', 600, 2, '0/600/', 'TenantMemberList', '会员列表', '/member/list', '#/views/member/list/index.vue', 'lucide:user-round', 2, 1, 1),
  (602, 'default', 600, 2, '0/600/', 'TenantMemberLevel', '会员等级', '/member/level', '#/views/member/level/index.vue', 'lucide:badge', 2, 1, 2),
  (603, 'default', 600, 2, '0/600/', 'TenantMemberPointsLog', '积分流水', '/member/points-log', '#/views/member/points-log/index.vue', 'lucide:coins', 2, 1, 3),
  (604, 'default', 600, 2, '0/600/', 'TenantMemberLoginLog', '会员登录日志', '/member/login-log', '#/views/member/login-log/index.vue', 'lucide:log-in', 2, 1, 4),
  (700, 'default', 0, 1, '0/', 'Content', '内容管理', '/cms', '', 'lucide:newspaper', 1, 1, 13),
  (701, 'default', 700, 2, '0/700/', 'CmsCategory', '内容分类', '/cms/category', '#/views/cms/category/index.vue', 'lucide:folder-tree', 2, 1, 1),
  (702, 'default', 700, 2, '0/700/', 'CmsArticle', '文章管理', '/cms/article', '#/views/cms/article/index.vue', 'lucide:file-text', 2, 1, 2),
  (703, 'default', 700, 2, '0/700/', 'CmsBlock', '页面区块', '/cms/block', '#/views/cms/block/index.vue', 'lucide:layout-template', 2, 1, 3),
  (800, 'default', 0, 1, '0/', 'Ops', '运维管理', '/ops', '', 'lucide:server-cog', 1, 1, 21),
  (801, 'default', 800, 2, '0/800/', 'OpsOverview', '运维总览', '/ops/overview', '#/views/ops/overview/index.vue', 'lucide:gauge', 2, 1, 1),
  (802, 'default', 800, 2, '0/800/', 'OpsCronLog', '任务日志', '/ops/cron-log', '#/views/ops/cron-log/index.vue', 'lucide:scroll-text', 2, 1, 2),
  (803, 'default', 800, 2, '0/800/', 'OpsMigration', '迁移状态', '/ops/migration', '#/views/ops/migration/index.vue', 'lucide:database-zap', 2, 1, 3),
  (804, 'default', 800, 2, '0/800/', 'OpsStorage', '存储状态', '/ops/storage', '#/views/ops/storage/index.vue', 'lucide:hard-drive', 2, 1, 4)
ON CONFLICT DO NOTHING;

INSERT INTO shared.admin_menu (id, tenant_id, pid, level, tree_path, name, title, path, component, icon, type, auth_code, status, sort)
VALUES
  (6010, 'default', 601, 3, '0/600/601/', 'TenantMemberListView', '查看会员', '', '', '', 3, 'member:tenant-member:list', 1, 0),
  (6011, 'default', 601, 3, '0/600/601/', 'TenantMemberAdd', '新增会员', '', '', '', 3, 'member:tenant-member:add', 1, 1),
  (6012, 'default', 601, 3, '0/600/601/', 'TenantMemberEdit', '编辑会员', '', '', '', 3, 'member:tenant-member:edit', 1, 2),
  (6013, 'default', 601, 3, '0/600/601/', 'TenantMemberDelete', '删除会员', '', '', '', 3, 'member:tenant-member:delete', 1, 3),
  (6014, 'default', 601, 3, '0/600/601/', 'TenantMemberStatus', '启停会员', '', '', '', 3, 'member:tenant-member:status', 1, 4),
  (6015, 'default', 601, 3, '0/600/601/', 'TenantMemberResetPassword', '重置会员密码', '', '', '', 3, 'member:tenant-member:reset-password', 1, 5),
  (6016, 'default', 601, 3, '0/600/601/', 'TenantMemberPointsAdjust', '调整积分', '', '', '', 3, 'member:tenant-member:points', 1, 6),
  (6020, 'default', 602, 3, '0/600/602/', 'TenantMemberLevelList', '查看会员等级', '', '', '', 3, 'member:level:list', 1, 0),
  (6021, 'default', 602, 3, '0/600/602/', 'TenantMemberLevelAdd', '新增会员等级', '', '', '', 3, 'member:level:add', 1, 1),
  (6022, 'default', 602, 3, '0/600/602/', 'TenantMemberLevelEdit', '编辑会员等级', '', '', '', 3, 'member:level:edit', 1, 2),
  (6023, 'default', 602, 3, '0/600/602/', 'TenantMemberLevelDelete', '删除会员等级', '', '', '', 3, 'member:level:delete', 1, 3),
  (6030, 'default', 603, 3, '0/600/603/', 'TenantMemberPointsLogList', '查看积分流水', '', '', '', 3, 'member:points-log:list', 1, 0),
  (6040, 'default', 604, 3, '0/600/604/', 'TenantMemberLoginLogList', '查看会员登录日志', '', '', '', 3, 'member:login-log:list', 1, 0),
  (7010, 'default', 701, 3, '0/700/701/', 'CmsCategoryList', '查看内容分类', '', '', '', 3, 'cms:category:list', 1, 0),
  (7011, 'default', 701, 3, '0/700/701/', 'CmsCategoryAdd', '新增内容分类', '', '', '', 3, 'cms:category:add', 1, 1),
  (7012, 'default', 701, 3, '0/700/701/', 'CmsCategoryEdit', '编辑内容分类', '', '', '', 3, 'cms:category:edit', 1, 2),
  (7013, 'default', 701, 3, '0/700/701/', 'CmsCategoryDelete', '删除内容分类', '', '', '', 3, 'cms:category:delete', 1, 3),
  (7020, 'default', 702, 3, '0/700/702/', 'CmsArticleList', '查看文章', '', '', '', 3, 'cms:article:list', 1, 0),
  (7021, 'default', 702, 3, '0/700/702/', 'CmsArticleAdd', '新增文章', '', '', '', 3, 'cms:article:add', 1, 1),
  (7022, 'default', 702, 3, '0/700/702/', 'CmsArticleEdit', '编辑文章', '', '', '', 3, 'cms:article:edit', 1, 2),
  (7023, 'default', 702, 3, '0/700/702/', 'CmsArticleDelete', '删除文章', '', '', '', 3, 'cms:article:delete', 1, 3),
  (7030, 'default', 703, 3, '0/700/703/', 'CmsBlockList', '查看页面区块', '', '', '', 3, 'cms:block:list', 1, 0),
  (7031, 'default', 703, 3, '0/700/703/', 'CmsBlockAdd', '新增页面区块', '', '', '', 3, 'cms:block:add', 1, 1),
  (7032, 'default', 703, 3, '0/700/703/', 'CmsBlockEdit', '编辑页面区块', '', '', '', 3, 'cms:block:edit', 1, 2),
  (7033, 'default', 703, 3, '0/700/703/', 'CmsBlockDelete', '删除页面区块', '', '', '', 3, 'cms:block:delete', 1, 3),
  (8010, 'default', 801, 3, '0/800/801/', 'OpsOverviewView', '查看运维总览', '', '', '', 3, 'ops:overview:list', 1, 0),
  (8020, 'default', 802, 3, '0/800/802/', 'OpsCronLogList', '查看任务日志', '', '', '', 3, 'ops:cron-log:list', 1, 0),
  (8030, 'default', 803, 3, '0/800/803/', 'OpsMigrationList', '查看迁移状态', '', '', '', 3, 'ops:migration:list', 1, 0),
  (8040, 'default', 804, 3, '0/800/804/', 'OpsStorageList', '查看存储状态', '', '', '', 3, 'ops:storage:list', 1, 0)
ON CONFLICT DO NOTHING;

INSERT INTO shared.admin_role_menu (id, tenant_id, role_id, menu_id, created_at)
VALUES
  (13000, 'default', 1, 600, NOW()),
  (13001, 'default', 1, 601, NOW()),
  (13002, 'default', 1, 602, NOW()),
  (13003, 'default', 1, 603, NOW()),
  (13004, 'default', 1, 604, NOW()),
  (13005, 'default', 1, 700, NOW()),
  (13006, 'default', 1, 701, NOW()),
  (13007, 'default', 1, 702, NOW()),
  (13008, 'default', 1, 703, NOW()),
  (13009, 'default', 1, 800, NOW()),
  (13010, 'default', 1, 801, NOW()),
  (13011, 'default', 1, 802, NOW()),
  (13012, 'default', 1, 803, NOW()),
  (13013, 'default', 1, 804, NOW()),
  (13014, 'default', 1, 6010, NOW()),
  (13015, 'default', 1, 6011, NOW()),
  (13016, 'default', 1, 6012, NOW()),
  (13017, 'default', 1, 6013, NOW()),
  (13018, 'default', 1, 6014, NOW()),
  (13019, 'default', 1, 6015, NOW()),
  (13020, 'default', 1, 6016, NOW()),
  (13021, 'default', 1, 6020, NOW()),
  (13022, 'default', 1, 6021, NOW()),
  (13023, 'default', 1, 6022, NOW()),
  (13024, 'default', 1, 6023, NOW()),
  (13025, 'default', 1, 6030, NOW()),
  (13026, 'default', 1, 6040, NOW()),
  (13027, 'default', 1, 7010, NOW()),
  (13028, 'default', 1, 7011, NOW()),
  (13029, 'default', 1, 7012, NOW()),
  (13030, 'default', 1, 7013, NOW()),
  (13031, 'default', 1, 7020, NOW()),
  (13032, 'default', 1, 7021, NOW()),
  (13033, 'default', 1, 7022, NOW()),
  (13034, 'default', 1, 7023, NOW()),
  (13035, 'default', 1, 7030, NOW()),
  (13036, 'default', 1, 7031, NOW()),
  (13037, 'default', 1, 7032, NOW()),
  (13038, 'default', 1, 7033, NOW()),
  (13039, 'default', 1, 8010, NOW()),
  (13040, 'default', 1, 8020, NOW()),
  (13041, 'default', 1, 8030, NOW()),
  (13042, 'default', 1, 8040, NOW())
ON CONFLICT DO NOTHING;

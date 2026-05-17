CREATE TABLE IF NOT EXISTS tenant_member_level (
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

CREATE UNIQUE INDEX IF NOT EXISTS uk_tenant_member_level_code ON tenant_member_level (tenant_id, code) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_tenant_member_level_tenant ON tenant_member_level (tenant_id);

CREATE TABLE IF NOT EXISTS tenant_member (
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

CREATE UNIQUE INDEX IF NOT EXISTS uk_tenant_member_username ON tenant_member (tenant_id, LOWER(username)) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS uk_tenant_member_phone ON tenant_member (tenant_id, phone) WHERE deleted_at IS NULL AND phone <> '';
CREATE UNIQUE INDEX IF NOT EXISTS uk_tenant_member_email ON tenant_member (tenant_id, LOWER(email)) WHERE deleted_at IS NULL AND email <> '';
CREATE INDEX IF NOT EXISTS idx_tenant_member_tenant ON tenant_member (tenant_id);
CREATE INDEX IF NOT EXISTS idx_tenant_member_status ON tenant_member (status);

CREATE TABLE IF NOT EXISTS tenant_member_points_log (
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

CREATE INDEX IF NOT EXISTS idx_tenant_member_points_log_tenant ON tenant_member_points_log (tenant_id);
CREATE INDEX IF NOT EXISTS idx_tenant_member_points_log_member ON tenant_member_points_log (member_id);

CREATE TABLE IF NOT EXISTS tenant_member_login_log (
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

CREATE INDEX IF NOT EXISTS idx_tenant_member_login_log_tenant ON tenant_member_login_log (tenant_id);
CREATE INDEX IF NOT EXISTS idx_tenant_member_login_log_created ON tenant_member_login_log (created_at);

CREATE TABLE IF NOT EXISTS cms_category (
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

CREATE UNIQUE INDEX IF NOT EXISTS uk_cms_category_slug ON cms_category (tenant_id, slug) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_cms_category_tenant ON cms_category (tenant_id);

CREATE TABLE IF NOT EXISTS cms_article (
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

CREATE UNIQUE INDEX IF NOT EXISTS uk_cms_article_slug ON cms_article (tenant_id, slug) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_cms_article_tenant ON cms_article (tenant_id);
CREATE INDEX IF NOT EXISTS idx_cms_article_status ON cms_article (status);

CREATE TABLE IF NOT EXISTS cms_page (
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

CREATE UNIQUE INDEX IF NOT EXISTS uk_cms_page_slug ON cms_page (tenant_id, slug) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_cms_page_tenant ON cms_page (tenant_id);

CREATE TABLE IF NOT EXISTS cms_block (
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

CREATE UNIQUE INDEX IF NOT EXISTS uk_cms_block_code ON cms_block (tenant_id, page_slug, code) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_cms_block_tenant ON cms_block (tenant_id);
CREATE INDEX IF NOT EXISTS idx_cms_block_page ON cms_block (page_slug);

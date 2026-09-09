-- Additive migration after the enterprise identity migrations; apply per reviewed schema.
ALTER TABLE __SCHEMA__.admin_identity_source DROP CONSTRAINT IF EXISTS admin_identity_source_kind_check;
ALTER TABLE __SCHEMA__.admin_identity_source ADD CONSTRAINT admin_identity_source_kind_check
 CHECK (kind IN ('ldap','wecom','feishu','lark','dingtalk','okta','authing','entra','google_workspace','keycloak','moka','beisen','oauth2','oidc','saml'));
COMMENT ON COLUMN __SCHEMA__.admin_identity_source.kind IS '身份源类型：目录适配器、仅人事同步 moka/beisen 或仅登录 oauth2/oidc/saml';
ALTER TABLE __SCHEMA__.admin_identity_ticket ADD COLUMN IF NOT EXISTS payload jsonb NOT NULL DEFAULT '{}'::jsonb;
ALTER TABLE __SCHEMA__.admin_identity_ticket DROP CONSTRAINT IF EXISTS admin_identity_ticket_payload_check;
ALTER TABLE __SCHEMA__.admin_identity_ticket ADD CONSTRAINT admin_identity_ticket_payload_check CHECK (jsonb_typeof(payload)='object');
COMMENT ON TABLE __SCHEMA__.admin_identity_ticket IS '五分钟有效的浏览器绑定登录票据；state 仅摘要，SAML 验证结果加密，消费即删除';
COMMENT ON COLUMN __SCHEMA__.admin_identity_ticket.payload IS 'SAML 已验证身份的加密临时快照；租户和票据 ID 绑定，OAuth/OIDC 留空，随票据消费或过期删除';
COMMENT ON COLUMN __SCHEMA__.admin_identity_ticket.state_hash IS 'OAuth/OIDC state 或 SAML RelayState 的 SHA-256 摘要';
COMMENT ON COLUMN __SCHEMA__.admin_identity_ticket.expires_at IS '浏览器登录请求截止时间，五分钟后失效';

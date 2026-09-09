-- Apply explicitly per initialized shared/tenant schema with hack/identity-migrate.
-- No data, credentials, or existing identity bindings are replaced.
ALTER TABLE __SCHEMA__.admin_identity_source
 DROP CONSTRAINT IF EXISTS admin_identity_source_kind_check;
ALTER TABLE __SCHEMA__.admin_identity_source
 ADD CONSTRAINT admin_identity_source_kind_check CHECK
 (kind IN ('ldap','wecom','lark','feishu','dingtalk','okta','authing','entra','google_workspace','keycloak','moka','beisen'));
COMMENT ON COLUMN __SCHEMA__.admin_identity_source.kind IS '来源类型；登录身份源或仅同步组织员工的人事数据源';
COMMENT ON COLUMN __SCHEMA__.admin_identity_source.auto_create IS '登录身份源允许准入且匹配角色后建号；人事数据源禁止建号';
COMMENT ON COLUMN __SCHEMA__.admin_identity_source.sync_interval IS '全量同步间隔秒数；登录身份源不大于状态有效期一半，人事数据源按配置执行';

ALTER TABLE __SCHEMA__.admin_identity_org_unit
 DROP CONSTRAINT IF EXISTS admin_identity_org_unit_status_check;
ALTER TABLE __SCHEMA__.admin_identity_org_unit
 ADD CONSTRAINT admin_identity_org_unit_status_check CHECK
 (status IN ('active','disabled','missing','revoked'));

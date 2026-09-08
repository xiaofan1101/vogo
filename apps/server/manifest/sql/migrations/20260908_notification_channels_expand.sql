-- Expand existing channels without rebuilding tables or deleting data.
ALTER TABLE __SCHEMA__.notification_channel DROP CONSTRAINT IF EXISTS notification_channel_channel_check;
ALTER TABLE __SCHEMA__.notification_channel ADD CONSTRAINT notification_channel_channel_check CHECK (channel IN ('email','sms','telegram','lark','wecom','dingtalk','webhook'));
ALTER TABLE __SCHEMA__.notification_delivery DROP CONSTRAINT IF EXISTS notification_delivery_channel_check;
ALTER TABLE __SCHEMA__.notification_delivery ADD CONSTRAINT notification_delivery_channel_check CHECK (channel IN ('email','sms','telegram','lark','wecom','dingtalk','webhook'));
COMMENT ON COLUMN __SCHEMA__.notification_channel.settings IS '加密的SMTP、短信、机器人或Webhook配置；密钥和完整网关URL不回显';
COMMENT ON COLUMN __SCHEMA__.notification_delivery.user_id IS '历史收件用户；共享机器人目标使用0，每条通知每个共享渠道只发送一次';
-- BEGIN NOTIFICATION TEMPLATES
CREATE TABLE IF NOT EXISTS __SCHEMA__.notification_message_template (
 id bigint PRIMARY KEY,
 tenant_id varchar(32) NOT NULL,
 code varchar(80) NOT NULL,
 name varchar(100) NOT NULL,
 title varchar(128) NOT NULL,
 content text NOT NULL,
 channels jsonb NOT NULL DEFAULT '["inbox"]' CHECK(jsonb_typeof(channels)='array'),
 status smallint NOT NULL DEFAULT 1 CHECK(status IN (1,2)),
 remark varchar(500) NOT NULL DEFAULT '',
 created_by bigint,
 updated_by bigint,
 created_at timestamptz NOT NULL DEFAULT now(),
 updated_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(tenant_id,code)
);
COMMENT ON TABLE __SCHEMA__.notification_message_template IS '多渠道通知内容模板，停用保留历史配置，通过专用权限管理';
COMMENT ON COLUMN __SCHEMA__.notification_message_template.created_by IS '创建人弱引用，可为系统0';
COMMENT ON COLUMN __SCHEMA__.notification_message_template.updated_by IS '更新人弱引用，可失联';
COMMENT ON COLUMN __SCHEMA__.notification_message_template.channels IS '发布时建议的渠道；应用模板不绕过发送权限和渠道启用校验';
CREATE INDEX IF NOT EXISTS notification_template_list_idx ON __SCHEMA__.notification_message_template(tenant_id,status,updated_at DESC,id DESC);
ALTER TABLE __SCHEMA__.notification_message_template ENABLE ROW LEVEL SECURITY;
ALTER TABLE __SCHEMA__.notification_message_template FORCE ROW LEVEL SECURITY;
DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_policies WHERE schemaname='__SCHEMA_NAME__' AND policyname='tenant_isolation_notification_message_template') THEN CREATE POLICY tenant_isolation_notification_message_template ON __SCHEMA__.notification_message_template USING (tenant_id=current_setting('app.tenant_id',true)) WITH CHECK (tenant_id=current_setting('app.tenant_id',true)); END IF; END $$;
GRANT SELECT,INSERT,UPDATE,DELETE ON __SCHEMA__.notification_message_template TO vogo_app;
INSERT INTO __SCHEMA__.admin_menu (id,tenant_id,pid,level,tree_path,name,title,path,component,icon,type,auth_code,status,sort) VALUES
(1903,'default',1900,2,'0/1900/','NotificationInbox','我的通知','/notification-center/inbox','#/views/notification-center/inbox.vue','lucide:inbox',2,'',1,0),
(1904,'default',1900,2,'0/1900/','NotificationTemplates','消息模板','/notification-center/templates','#/views/notification-center/templates.vue','lucide:files',2,'notification:template:list',1,3),
(1905,'default',1900,2,'0/1900/','NotificationPublish','发布通知','/notification-center/publish','#/views/notification-center/publish.vue','lucide:send',2,'system:notice:list',1,4),
(19040,'default',1904,3,'0/1900/1904/','NotificationTemplateList','查看消息模板','','','',3,'notification:template:list',1,0),
(19041,'default',1904,3,'0/1900/1904/','NotificationTemplateManage','管理消息模板','','','',3,'notification:template:manage',1,1)
ON CONFLICT DO NOTHING;
INSERT INTO __SCHEMA__.admin_role_menu (id,tenant_id,role_id,menu_id,created_at) SELECT 1900000+m.id,'default',r.id,m.id,CURRENT_TIMESTAMP FROM __SCHEMA__.admin_menu m JOIN __SCHEMA__.admin_role r ON r.tenant_id='default' AND r.code='superadmin' AND r.deleted_at IS NULL WHERE m.tenant_id='default' AND m.id IN (1903,1904,1905,19040,19041) ON CONFLICT DO NOTHING;
-- END NOTIFICATION TEMPLATES

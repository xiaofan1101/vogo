ALTER TABLE __SCHEMA__.job_alert_rule DROP CONSTRAINT IF EXISTS chk_job_alert_rule_channel;
ALTER TABLE __SCHEMA__.job_alert_rule ADD CONSTRAINT chk_job_alert_rule_channel CHECK (channel IN ('inbox','email','webhook'));
-- Explicit additive migration; no startup DDL or data cleanup.
ALTER TABLE __SCHEMA__.admin_notice ADD COLUMN IF NOT EXISTS source_kind character varying(16) DEFAULT 'announcement' NOT NULL CHECK (source_kind IN ('announcement','system','task'));
ALTER TABLE __SCHEMA__.admin_notice ADD COLUMN IF NOT EXISTS source_key character varying(128) DEFAULT '' NOT NULL;
ALTER TABLE __SCHEMA__.admin_notice ADD COLUMN IF NOT EXISTS delivery_settings jsonb DEFAULT '{}' NOT NULL CHECK (jsonb_typeof(delivery_settings)='object');

-- BEGIN NOTIFICATION CENTER
COMMENT ON COLUMN __SCHEMA__.admin_notice.source_kind IS '通知来源分类：公告、系统提醒或任务告警';
COMMENT ON COLUMN __SCHEMA__.admin_notice.source_key IS '系统事件幂等标识，弱引用；允许源事件清理后失联';
COMMENT ON COLUMN __SCHEMA__.admin_notice.delivery_settings IS '首次发布的渠道与短信模板变量配置；发布后修改不重复投递';
CREATE UNIQUE INDEX IF NOT EXISTS admin_notice_source_once_idx ON __SCHEMA__.admin_notice(tenant_id,source_kind,source_key) WHERE source_key<>'';
CREATE INDEX IF NOT EXISTS admin_notice_inbox_category_idx ON __SCHEMA__.admin_notice(tenant_id,source_kind,published_at DESC,id DESC) WHERE deleted_at IS NULL AND status=1;
CREATE TABLE IF NOT EXISTS __SCHEMA__.notification_channel (
    id bigint NOT NULL PRIMARY KEY,
    tenant_id character varying(32) NOT NULL,
    channel character varying(16) NOT NULL CHECK (channel IN ('email','sms')),
    status smallint DEFAULT 2 NOT NULL CHECK (status IN (1,2)),
    settings jsonb NOT NULL CHECK (jsonb_typeof(settings)='object'),
    created_by bigint,
    updated_by bigint,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT notification_channel_tenant_kind_key UNIQUE (tenant_id,channel)
);
CREATE TABLE IF NOT EXISTS __SCHEMA__.notification_delivery (
    id bigint NOT NULL PRIMARY KEY,
    tenant_id character varying(32) NOT NULL,
    notice_id bigint NOT NULL,
    user_id bigint NOT NULL,
    title character varying(128) NOT NULL,
    user_name character varying(100) DEFAULT '' NOT NULL,
    channel character varying(16) NOT NULL CHECK (channel IN ('email','sms')),
    receiver_masked character varying(200) DEFAULT '' NOT NULL,
    payload jsonb NOT NULL CHECK (jsonb_typeof(payload)='object'),
    status character varying(16) DEFAULT 'queued' NOT NULL CHECK (status IN ('queued','sending','sent','failed','unknown','cancelled')),
    attempts integer DEFAULT 0 NOT NULL CHECK (attempts>=0),
    lease_until timestamp with time zone,
    sent_at timestamp with time zone,
    error character varying(200) DEFAULT '' NOT NULL,
    created_by bigint,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT notification_delivery_once_key UNIQUE (tenant_id,notice_id,user_id,channel)
);
CREATE INDEX IF NOT EXISTS notification_delivery_claim_idx ON __SCHEMA__.notification_delivery(tenant_id,status,id);
CREATE INDEX IF NOT EXISTS notification_delivery_retention_idx ON __SCHEMA__.notification_delivery(tenant_id,created_at,id) WHERE status IN ('sent','failed','unknown','cancelled');
CREATE INDEX IF NOT EXISTS notification_delivery_lease_idx ON __SCHEMA__.notification_delivery(tenant_id,lease_until,id) WHERE status='sending';
COMMENT ON TABLE __SCHEMA__.notification_channel IS '租户通知渠道配置，配置整体加密；通过专用功能权限管理';
COMMENT ON TABLE __SCHEMA__.notification_delivery IS '通知外部投递历史及持久化队列；终态默认保留90天，按租户分批清理';
COMMENT ON COLUMN __SCHEMA__.notification_channel.settings IS '加密的SMTP或短信HTTP网关配置，密钥禁止回显';
COMMENT ON COLUMN __SCHEMA__.notification_delivery.notice_id IS '消息历史快照引用，可失联；发送前校验消息有效，删除消息取消排队';
COMMENT ON COLUMN __SCHEMA__.notification_delivery.user_id IS '收件人历史快照引用，可失联；保留脱敏接收人，发送前校验用户有效';
COMMENT ON COLUMN __SCHEMA__.notification_delivery.payload IS '加密的接收地址、内容和短信模板变量快照；模板为可失联引用，发送时重新校验';
COMMENT ON COLUMN __SCHEMA__.notification_delivery.receiver_masked IS '收件地址脱敏快照，真实地址仅存于加密载荷';
COMMENT ON COLUMN __SCHEMA__.notification_delivery.status IS 'queued排队，sending发送中，sent已交供应商，failed明确失败，unknown结果待确认，cancelled取消';
ALTER TABLE __SCHEMA__.notification_channel ENABLE ROW LEVEL SECURITY;
ALTER TABLE __SCHEMA__.notification_channel FORCE ROW LEVEL SECURITY;
DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_policies WHERE schemaname='__SCHEMA_NAME__' AND policyname='tenant_isolation_notification_channel') THEN CREATE POLICY tenant_isolation_notification_channel ON __SCHEMA__.notification_channel USING (tenant_id=current_setting('app.tenant_id',true)) WITH CHECK (tenant_id=current_setting('app.tenant_id',true)); END IF; END $$;
GRANT SELECT,INSERT,UPDATE,DELETE ON __SCHEMA__.notification_channel TO vogo_app;
COMMENT ON COLUMN __SCHEMA__.notification_channel.created_by IS '操作人弱引用，允许系统0或人员清理后失联';
ALTER TABLE __SCHEMA__.notification_delivery ENABLE ROW LEVEL SECURITY;
ALTER TABLE __SCHEMA__.notification_delivery FORCE ROW LEVEL SECURITY;
DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_policies WHERE schemaname='__SCHEMA_NAME__' AND policyname='tenant_isolation_notification_delivery') THEN CREATE POLICY tenant_isolation_notification_delivery ON __SCHEMA__.notification_delivery USING (tenant_id=current_setting('app.tenant_id',true)) WITH CHECK (tenant_id=current_setting('app.tenant_id',true)); END IF; END $$;
GRANT SELECT,INSERT,UPDATE,DELETE ON __SCHEMA__.notification_delivery TO vogo_app;
COMMENT ON COLUMN __SCHEMA__.notification_delivery.created_by IS '操作人弱引用，允许系统0或人员清理后失联';
COMMENT ON COLUMN __SCHEMA__.notification_channel.updated_by IS '最后操作人弱引用，允许人员清理后失联';
INSERT INTO __SCHEMA__.admin_menu (id,tenant_id,pid,level,tree_path,name,title,path,component,icon,type,auth_code,status,sort) VALUES
(1900,'default',0,1,'0/','NotificationCenter','通知中心','/notification-center','','lucide:bell',1,'',1,11),
(1901,'default',1900,2,'0/1900/','NotificationDeliveries','投递记录','/notification-center/deliveries','#/views/notification-center/index.vue','lucide:send',2,'notification:delivery:list',1,1),
(1902,'default',1900,2,'0/1900/','NotificationChannels','渠道配置','/notification-center/channels','#/views/notification-center/channels.vue','lucide:radio',2,'notification:channel:list',1,2),
(19010,'default',1901,3,'0/1900/1901/','NotificationDeliveryList','查询投递记录','','','',3,'notification:delivery:list',1,0),
(19011,'default',1901,3,'0/1900/1901/','NotificationSend','公告外部渠道投递','','','',3,'notification:send',1,1),
(19012,'default',1901,3,'0/1900/1901/','NotificationRetry','重试明确失败的投递','','','',3,'notification:delivery:retry',1,2),
(19020,'default',1902,3,'0/1900/1902/','NotificationChannelList','查看渠道配置','','','',3,'notification:channel:list',1,0),
(19021,'default',1902,3,'0/1900/1902/','NotificationChannelManage','配置通知渠道','','','',3,'notification:channel:manage',1,1) ON CONFLICT DO NOTHING;
INSERT INTO __SCHEMA__.admin_role_menu (id,tenant_id,role_id,menu_id,created_at) SELECT 1900000+m.id,'default',r.id,m.id,CURRENT_TIMESTAMP FROM __SCHEMA__.admin_menu m JOIN __SCHEMA__.admin_role r ON r.tenant_id='default' AND r.code='superadmin' AND r.deleted_at IS NULL WHERE m.tenant_id='default' AND m.id IN (1900,1901,1902,19010,19011,19012,19020,19021) ON CONFLICT DO NOTHING;
-- END NOTIFICATION CENTER

-- BEGIN FLOW CENTER
-- Additive migration, run explicitly per reviewed schema. No startup DDL.
CREATE TABLE IF NOT EXISTS __SCHEMA__.flow_definition (
id bigint PRIMARY KEY,
tenant_id varchar(32) NOT NULL,
code varchar(80) NOT NULL,
name varchar(128) NOT NULL,
category varchar(80) DEFAULT '' NOT NULL,
description varchar(1000) DEFAULT '' NOT NULL,
enabled boolean DEFAULT false NOT NULL,
draft jsonb DEFAULT '{"fields":[],"steps":[]}' NOT NULL CHECK (jsonb_typeof(draft)='object'),
revision integer DEFAULT 1 NOT NULL CHECK(revision>0),
published_version_id bigint DEFAULT 0 NOT NULL,
created_by bigint NOT NULL,
updated_by bigint NOT NULL,
created_at timestamptz DEFAULT now() NOT NULL,
updated_at timestamptz DEFAULT now() NOT NULL,
UNIQUE(tenant_id,code)
);
COMMENT ON TABLE __SCHEMA__.flow_definition IS '流程中心；关系及保留规则见 docs/design/flow-center.md';
COMMENT ON COLUMN __SCHEMA__.flow_definition.published_version_id IS '同租户身份或历史快照引用；配置写入时校验，历史允许原对象失联';
COMMENT ON COLUMN __SCHEMA__.flow_definition.created_by IS '同租户身份或历史快照引用；配置写入时校验，历史允许原对象失联';
COMMENT ON COLUMN __SCHEMA__.flow_definition.updated_by IS '同租户身份或历史快照引用；配置写入时校验，历史允许原对象失联';
ALTER TABLE __SCHEMA__.flow_definition ENABLE ROW LEVEL SECURITY;
ALTER TABLE __SCHEMA__.flow_definition FORCE ROW LEVEL SECURITY;
DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_policies WHERE schemaname='__SCHEMA_NAME__' AND policyname='tenant_isolation_flow_definition') THEN CREATE POLICY tenant_isolation_flow_definition ON __SCHEMA__.flow_definition USING (tenant_id=current_setting('app.tenant_id',true)) WITH CHECK (tenant_id=current_setting('app.tenant_id',true)); END IF; END $$;
GRANT SELECT,INSERT,UPDATE,DELETE ON __SCHEMA__.flow_definition TO vogo_app;
CREATE TABLE IF NOT EXISTS __SCHEMA__.flow_version (
id bigint PRIMARY KEY,
tenant_id varchar(32) NOT NULL,
definition_id bigint NOT NULL,
version integer NOT NULL CHECK(version>0),
name varchar(128) NOT NULL,
category varchar(80) DEFAULT '' NOT NULL,
config jsonb NOT NULL CHECK(jsonb_typeof(config)='object'),
created_by bigint NOT NULL,
created_at timestamptz DEFAULT now() NOT NULL,
UNIQUE(tenant_id,definition_id,version)
);
COMMENT ON TABLE __SCHEMA__.flow_version IS '流程中心；关系及保留规则见 docs/design/flow-center.md';
COMMENT ON COLUMN __SCHEMA__.flow_version.definition_id IS '同租户强关系，写入时验证，随父记录清理';
COMMENT ON COLUMN __SCHEMA__.flow_version.created_by IS '同租户身份或历史快照引用；配置写入时校验，历史允许原对象失联';
ALTER TABLE __SCHEMA__.flow_version ENABLE ROW LEVEL SECURITY;
ALTER TABLE __SCHEMA__.flow_version FORCE ROW LEVEL SECURITY;
DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_policies WHERE schemaname='__SCHEMA_NAME__' AND policyname='tenant_isolation_flow_version') THEN CREATE POLICY tenant_isolation_flow_version ON __SCHEMA__.flow_version USING (tenant_id=current_setting('app.tenant_id',true)) WITH CHECK (tenant_id=current_setting('app.tenant_id',true)); END IF; END $$;
GRANT SELECT,INSERT,UPDATE,DELETE ON __SCHEMA__.flow_version TO vogo_app;
CREATE TABLE IF NOT EXISTS __SCHEMA__.flow_definition_role (
id bigint PRIMARY KEY,
tenant_id varchar(32) NOT NULL,
definition_id bigint NOT NULL,
role_id bigint NOT NULL,
UNIQUE(tenant_id,definition_id,role_id)
);
COMMENT ON TABLE __SCHEMA__.flow_definition_role IS '流程中心；关系及保留规则见 docs/design/flow-center.md';
COMMENT ON COLUMN __SCHEMA__.flow_definition_role.definition_id IS '同租户强关系，写入时验证，随父记录清理';
COMMENT ON COLUMN __SCHEMA__.flow_definition_role.role_id IS '同租户身份或历史快照引用；配置写入时校验，历史允许原对象失联';
ALTER TABLE __SCHEMA__.flow_definition_role ENABLE ROW LEVEL SECURITY;
ALTER TABLE __SCHEMA__.flow_definition_role FORCE ROW LEVEL SECURITY;
DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_policies WHERE schemaname='__SCHEMA_NAME__' AND policyname='tenant_isolation_flow_definition_role') THEN CREATE POLICY tenant_isolation_flow_definition_role ON __SCHEMA__.flow_definition_role USING (tenant_id=current_setting('app.tenant_id',true)) WITH CHECK (tenant_id=current_setting('app.tenant_id',true)); END IF; END $$;
GRANT SELECT,INSERT,UPDATE,DELETE ON __SCHEMA__.flow_definition_role TO vogo_app;
CREATE TABLE IF NOT EXISTS __SCHEMA__.flow_instance (
id bigint PRIMARY KEY,
tenant_id varchar(32) NOT NULL,
definition_id bigint NOT NULL,
version_id bigint NOT NULL,
version integer NOT NULL,
flow_name varchar(128) NOT NULL,
number varchar(80) NOT NULL,
title varchar(128) NOT NULL,
initiator_id bigint NOT NULL,
initiator_name varchar(100) NOT NULL,
dept_id bigint DEFAULT 0 NOT NULL,
business_key varchar(128) DEFAULT '' NOT NULL,
request_key varchar(80) NOT NULL,
request_hash varchar(64) NOT NULL,
priority varchar(16) DEFAULT 'normal' NOT NULL CHECK(priority IN ('normal','urgent','critical')),
status varchar(16) DEFAULT 'running' NOT NULL CHECK(status IN ('running','returned','blocked','approved','rejected','cancelled')),
step_index integer DEFAULT 0 NOT NULL CHECK(step_index>=0),
round integer DEFAULT 1 NOT NULL CHECK(round>0),
revision integer DEFAULT 1 NOT NULL CHECK(revision>0),
form_data jsonb NOT NULL CHECK(jsonb_typeof(form_data)='object'),
config_snapshot jsonb NOT NULL CHECK(jsonb_typeof(config_snapshot)='object'),
created_at timestamptz DEFAULT now() NOT NULL,
updated_at timestamptz DEFAULT now() NOT NULL,
ended_at timestamptz,
UNIQUE(tenant_id,number),
UNIQUE(tenant_id,request_key),
CHECK ((status IN ('approved','rejected','cancelled')) = (ended_at IS NOT NULL))
);
COMMENT ON TABLE __SCHEMA__.flow_instance IS '流程中心；关系及保留规则见 docs/design/flow-center.md';
COMMENT ON COLUMN __SCHEMA__.flow_instance.definition_id IS '同租户身份或历史快照引用；配置写入时校验，历史允许原对象失联';
COMMENT ON COLUMN __SCHEMA__.flow_instance.version_id IS '同租户身份或历史快照引用；配置写入时校验，历史允许原对象失联';
COMMENT ON COLUMN __SCHEMA__.flow_instance.initiator_id IS '同租户身份或历史快照引用；配置写入时校验，历史允许原对象失联';
COMMENT ON COLUMN __SCHEMA__.flow_instance.dept_id IS '同租户身份或历史快照引用；配置写入时校验，历史允许原对象失联';
ALTER TABLE __SCHEMA__.flow_instance ENABLE ROW LEVEL SECURITY;
ALTER TABLE __SCHEMA__.flow_instance FORCE ROW LEVEL SECURITY;
DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_policies WHERE schemaname='__SCHEMA_NAME__' AND policyname='tenant_isolation_flow_instance') THEN CREATE POLICY tenant_isolation_flow_instance ON __SCHEMA__.flow_instance USING (tenant_id=current_setting('app.tenant_id',true)) WITH CHECK (tenant_id=current_setting('app.tenant_id',true)); END IF; END $$;
GRANT SELECT,INSERT,UPDATE,DELETE ON __SCHEMA__.flow_instance TO vogo_app;
CREATE TABLE IF NOT EXISTS __SCHEMA__.flow_task (
id bigint PRIMARY KEY,
tenant_id varchar(32) NOT NULL,
instance_id bigint NOT NULL,
step_index integer NOT NULL CHECK(step_index>=0),
step_name varchar(128) NOT NULL,
round integer NOT NULL CHECK(round>0),
assignee_id bigint NOT NULL,
assignee_name varchar(100) NOT NULL,
original_user_id bigint NOT NULL,
kind varchar(16) NOT NULL CHECK(kind IN ('approval','cc')),
status varchar(16) DEFAULT 'pending' NOT NULL CHECK(status IN ('pending','approved','rejected','returned','read','cancelled')),
due_at timestamptz,
reminded_at timestamptz,
created_at timestamptz DEFAULT now() NOT NULL,
completed_at timestamptz,
UNIQUE(tenant_id,instance_id,round,step_index,assignee_id,kind)
);
COMMENT ON TABLE __SCHEMA__.flow_task IS '流程中心；关系及保留规则见 docs/design/flow-center.md';
COMMENT ON COLUMN __SCHEMA__.flow_task.instance_id IS '同租户强关系，写入时验证，随父记录清理';
COMMENT ON COLUMN __SCHEMA__.flow_task.assignee_id IS '同租户身份或历史快照引用；配置写入时校验，历史允许原对象失联';
COMMENT ON COLUMN __SCHEMA__.flow_task.original_user_id IS '同租户身份或历史快照引用；配置写入时校验，历史允许原对象失联';
ALTER TABLE __SCHEMA__.flow_task ENABLE ROW LEVEL SECURITY;
ALTER TABLE __SCHEMA__.flow_task FORCE ROW LEVEL SECURITY;
DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_policies WHERE schemaname='__SCHEMA_NAME__' AND policyname='tenant_isolation_flow_task') THEN CREATE POLICY tenant_isolation_flow_task ON __SCHEMA__.flow_task USING (tenant_id=current_setting('app.tenant_id',true)) WITH CHECK (tenant_id=current_setting('app.tenant_id',true)); END IF; END $$;
GRANT SELECT,INSERT,UPDATE,DELETE ON __SCHEMA__.flow_task TO vogo_app;
CREATE TABLE IF NOT EXISTS __SCHEMA__.flow_event (
id bigint PRIMARY KEY,
tenant_id varchar(32) NOT NULL,
instance_id bigint NOT NULL,
task_id bigint DEFAULT 0 NOT NULL,
actor_id bigint DEFAULT 0 NOT NULL,
actor_name varchar(100) DEFAULT '' NOT NULL,
action varchar(32) NOT NULL,
comment varchar(2000) DEFAULT '' NOT NULL,
request_key varchar(80) NOT NULL,
request_hash varchar(64) DEFAULT '' NOT NULL,
created_at timestamptz DEFAULT now() NOT NULL,
UNIQUE(tenant_id,instance_id,request_key)
);
COMMENT ON TABLE __SCHEMA__.flow_event IS '流程中心；关系及保留规则见 docs/design/flow-center.md';
COMMENT ON COLUMN __SCHEMA__.flow_event.instance_id IS '同租户强关系，写入时验证，随父记录清理';
COMMENT ON COLUMN __SCHEMA__.flow_event.task_id IS '同租户身份或历史快照引用；配置写入时校验，历史允许原对象失联';
COMMENT ON COLUMN __SCHEMA__.flow_event.actor_id IS '同租户身份或历史快照引用；配置写入时校验，历史允许原对象失联';
ALTER TABLE __SCHEMA__.flow_event ENABLE ROW LEVEL SECURITY;
ALTER TABLE __SCHEMA__.flow_event FORCE ROW LEVEL SECURITY;
DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_policies WHERE schemaname='__SCHEMA_NAME__' AND policyname='tenant_isolation_flow_event') THEN CREATE POLICY tenant_isolation_flow_event ON __SCHEMA__.flow_event USING (tenant_id=current_setting('app.tenant_id',true)) WITH CHECK (tenant_id=current_setting('app.tenant_id',true)); END IF; END $$;
GRANT SELECT,INSERT,UPDATE,DELETE ON __SCHEMA__.flow_event TO vogo_app;
CREATE TABLE IF NOT EXISTS __SCHEMA__.flow_delegation (
id bigint PRIMARY KEY,
tenant_id varchar(32) NOT NULL,
user_id bigint NOT NULL,
delegate_id bigint NOT NULL,
starts_at timestamptz NOT NULL,
ends_at timestamptz NOT NULL,
enabled boolean DEFAULT true NOT NULL,
revision integer DEFAULT 1 NOT NULL CHECK(revision>0),
updated_at timestamptz DEFAULT now() NOT NULL,
CHECK(user_id<>delegate_id),
CHECK(ends_at>starts_at),
UNIQUE(tenant_id,user_id)
);
COMMENT ON TABLE __SCHEMA__.flow_delegation IS '流程中心；关系及保留规则见 docs/design/flow-center.md';
COMMENT ON COLUMN __SCHEMA__.flow_delegation.user_id IS '同租户身份或历史快照引用；配置写入时校验，历史允许原对象失联';
COMMENT ON COLUMN __SCHEMA__.flow_delegation.delegate_id IS '同租户身份或历史快照引用；配置写入时校验，历史允许原对象失联';
ALTER TABLE __SCHEMA__.flow_delegation ENABLE ROW LEVEL SECURITY;
ALTER TABLE __SCHEMA__.flow_delegation FORCE ROW LEVEL SECURITY;
DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_policies WHERE schemaname='__SCHEMA_NAME__' AND policyname='tenant_isolation_flow_delegation') THEN CREATE POLICY tenant_isolation_flow_delegation ON __SCHEMA__.flow_delegation USING (tenant_id=current_setting('app.tenant_id',true)) WITH CHECK (tenant_id=current_setting('app.tenant_id',true)); END IF; END $$;
GRANT SELECT,INSERT,UPDATE,DELETE ON __SCHEMA__.flow_delegation TO vogo_app;
CREATE TABLE IF NOT EXISTS __SCHEMA__.flow_runtime (
id bigint PRIMARY KEY,
tenant_id varchar(32) NOT NULL,
enabled boolean DEFAULT true NOT NULL,
max_active integer DEFAULT 50 NOT NULL CHECK(max_active BETWEEN 1 AND 500),
default_due_hours integer DEFAULT 24 NOT NULL CHECK(default_due_hours BETWEEN 1 AND 8760),
reminder_minutes integer DEFAULT 240 NOT NULL CHECK(reminder_minutes BETWEEN 5 AND 10080),
history_days integer DEFAULT 180 NOT NULL CHECK(history_days BETWEEN 30 AND 3650),
timeout_enabled boolean DEFAULT true NOT NULL,
revision integer DEFAULT 1 NOT NULL CHECK(revision>0),
updated_by bigint DEFAULT 0 NOT NULL,
updated_at timestamptz DEFAULT now() NOT NULL,
UNIQUE(tenant_id)
);
COMMENT ON TABLE __SCHEMA__.flow_runtime IS '流程中心；关系及保留规则见 docs/design/flow-center.md';
COMMENT ON COLUMN __SCHEMA__.flow_runtime.updated_by IS '同租户身份或历史快照引用；配置写入时校验，历史允许原对象失联';
ALTER TABLE __SCHEMA__.flow_runtime ENABLE ROW LEVEL SECURITY;
ALTER TABLE __SCHEMA__.flow_runtime FORCE ROW LEVEL SECURITY;
DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_policies WHERE schemaname='__SCHEMA_NAME__' AND policyname='tenant_isolation_flow_runtime') THEN CREATE POLICY tenant_isolation_flow_runtime ON __SCHEMA__.flow_runtime USING (tenant_id=current_setting('app.tenant_id',true)) WITH CHECK (tenant_id=current_setting('app.tenant_id',true)); END IF; END $$;
GRANT SELECT,INSERT,UPDATE,DELETE ON __SCHEMA__.flow_runtime TO vogo_app;
CREATE INDEX IF NOT EXISTS flow_definition_list_idx ON __SCHEMA__.flow_definition(tenant_id,updated_at DESC,id DESC);
CREATE INDEX IF NOT EXISTS flow_instance_list_idx ON __SCHEMA__.flow_instance(tenant_id,created_at DESC,id DESC);
CREATE INDEX IF NOT EXISTS flow_instance_creator_idx ON __SCHEMA__.flow_instance(tenant_id,initiator_id,status);
CREATE UNIQUE INDEX IF NOT EXISTS flow_instance_business_active_idx ON __SCHEMA__.flow_instance(tenant_id,definition_id,business_key) WHERE business_key<>'' AND status IN ('running','returned','blocked');
CREATE INDEX IF NOT EXISTS flow_instance_retention_idx ON __SCHEMA__.flow_instance(tenant_id,ended_at,id) WHERE ended_at IS NOT NULL;
CREATE INDEX IF NOT EXISTS flow_task_inbox_idx ON __SCHEMA__.flow_task(tenant_id,assignee_id,kind,status,id DESC);
CREATE INDEX IF NOT EXISTS flow_task_due_idx ON __SCHEMA__.flow_task(tenant_id,due_at,id) WHERE status='pending' AND kind='approval';
CREATE INDEX IF NOT EXISTS flow_event_history_idx ON __SCHEMA__.flow_event(tenant_id,instance_id,created_at,id);
COMMENT ON COLUMN __SCHEMA__.flow_instance.config_snapshot IS '不可变流程版本快照，历史查询不依赖配置对象';
COMMENT ON COLUMN __SCHEMA__.flow_instance.ended_at IS '终态默认保留180天，按租户每批最多100条联动清理任务和事件';
COMMENT ON COLUMN __SCHEMA__.flow_definition.draft IS '结构可变的表单字段及审批节点配置，发布时严格校验';

INSERT INTO __SCHEMA__.admin_menu (id,tenant_id,pid,level,tree_path,name,title,path,component,icon,type,auth_code,status,sort) VALUES
(2000,'default',0,1,'0/','FlowCenter','流程中心','/flow-center','','lucide:workflow',1,'',1,12),
(2001,'default',2000,2,'0/2000/','FlowTodo','我的待办','/flow-center/todo','#/views/flow-center/todo.vue','lucide:clipboard-check',2,'flow:task:list',1,1),
(2002,'default',2000,2,'0/2000/','FlowLaunch','发起流程','/flow-center/start','#/views/flow-center/start.vue','lucide:send',2,'flow:start',1,2),
(2003,'default',2000,2,'0/2000/','FlowInstances','流程实例','/flow-center/instances','#/views/flow-center/instances.vue','lucide:git-pull-request',2,'flow:instance:list',1,3),
(2004,'default',2000,2,'0/2000/','FlowDefinitions','流程定义','/flow-center/definitions','#/views/flow-center/definitions.vue','lucide:workflow',2,'flow:definition:list',1,4),
(2005,'default',2000,2,'0/2000/','FlowHealth','流程体检','/flow-center/health','#/views/flow-center/health.vue','lucide:heart-pulse',2,'flow:health',1,5),
(2006,'default',2000,2,'0/2000/','FlowRuntime','运行配置','/flow-center/runtime','#/views/flow-center/runtime.vue','lucide:settings',2,'flow:runtime:list',1,6),
(20010,'default',2001,3,'0/2000/2001/','FlowTaskList','查看我的待办','','','',3,'flow:task:list',1,0),
(20011,'default',2001,3,'0/2000/2001/','FlowTaskHandle','办理审批和设置委托','','','',3,'flow:task:handle',1,1),
(20020,'default',2002,3,'0/2000/2002/','FlowStart','发起及撤回本人的流程','','','',3,'flow:start',1,0),
(20030,'default',2003,3,'0/2000/2003/','FlowInstanceList','查看相关流程实例','','','',3,'flow:instance:list',1,0),
(20031,'default',2003,3,'0/2000/2003/','FlowInstanceManage','管理数据范围内的流程','','','',3,'flow:instance:manage',1,1),
(20040,'default',2004,3,'0/2000/2004/','FlowDefinitionList','查看流程定义','','','',3,'flow:definition:list',1,0),
(20041,'default',2004,3,'0/2000/2004/','FlowDefinitionManage','编辑流程及发起授权','','','',3,'flow:definition:manage',1,1),
(20042,'default',2004,3,'0/2000/2004/','FlowDefinitionPublish','发布流程版本','','','',3,'flow:definition:publish',1,2),
(20050,'default',2005,3,'0/2000/2005/','FlowHealthCheck','检查流程问题','','','',3,'flow:health',1,0),
(20060,'default',2006,3,'0/2000/2006/','FlowRuntimeList','查看流程运行配置','','','',3,'flow:runtime:list',1,0),
(20061,'default',2006,3,'0/2000/2006/','FlowRuntimeManage','修改流程运行配置','','','',3,'flow:runtime:manage',1,1) ON CONFLICT DO NOTHING;
INSERT INTO __SCHEMA__.admin_role_menu (id,tenant_id,role_id,menu_id,created_at) SELECT 2000000+m.id,'default',r.id,m.id,CURRENT_TIMESTAMP FROM __SCHEMA__.admin_menu m JOIN __SCHEMA__.admin_role r ON r.tenant_id='default' AND r.code='superadmin' AND r.deleted_at IS NULL WHERE m.tenant_id='default' AND m.id IN (2000,2001,2002,2003,2004,2005,2006,20010,20011,20020,20030,20031,20040,20041,20042,20050,20060,20061) ON CONFLICT DO NOTHING;
-- END FLOW CENTER

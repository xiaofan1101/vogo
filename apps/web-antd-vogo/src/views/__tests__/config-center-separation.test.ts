import { existsSync, readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";

import { describe, expect, it } from "vitest";

function routePath(relativePath: string) {
  return fileURLToPath(new URL(relativePath, import.meta.url));
}

function readSource(relativePath: string) {
  return readFileSync(routePath(relativePath), "utf8");
}

describe("config menu separation", () => {
  it("keeps system config separate and exposes app config plus shared agent menus", () => {
    const systemRoute = readSource("../../router/routes/modules/system.ts");
    const dataIntegrationRoute = readSource("../../router/routes/modules/data-integration.ts");
    const strategyRoute = readSource("../../router/routes/modules/strategy.ts");
    const systemConfigPage = readSource("../system/config/index.vue");
    const systemConfigApi = readSource("../../api/system/config.ts");

    expect(systemRoute).toContain('title: "系统配置"');
    expect(systemConfigPage).toContain("系统配置");
    expect(systemConfigPage).toContain("基础配置");
    expect(systemConfigPage).toContain("安全策略");
    expect(systemConfigPage).toContain("登录授权");
    expect(systemConfigPage).toContain("上传配置");
    expect(systemConfigPage).toContain("对象存储");
    expect(systemConfigPage).toContain("审计配置");
    expect(systemConfigPage).toContain("configGroups");
    expect(systemConfigPage).toContain("使用须知");
    expect(systemConfigPage).toContain("activeGroupKey");
    expect(systemConfigPage).toContain("system-config-tabs");
    expect(systemConfigPage).toContain("isDirty");
    expect(systemConfigPage).toContain("onBeforeRouteLeave");
    expect(systemConfigPage).toContain("beforeunload");
    expect(systemConfigPage).toContain("有未保存的修改");
    expect(systemConfigPage).toContain("离开后未保存修改将失效");
    expect(systemConfigPage).toContain("saveAllGroups");
    expect(systemConfigPage).not.toContain("xl:grid-cols-2");
    expect(systemConfigApi).toContain('"/admin/config/list"');
    expect(systemConfigApi).not.toContain("/admin/config/center");
    expect(systemConfigPage).not.toContain("新增配置");
    expect(systemConfigPage).not.toContain("删除配置");
    expect(systemConfigPage).not.toContain('dataIndex: "key"');
    expect(systemConfigPage).not.toContain("Agent 接入配置");
    expect(systemConfigPage).not.toContain("高级配置项");
    expect(systemConfigPage).not.toContain("病毒扫描");
    expect(systemConfigPage).not.toContain("ClamAV");
    expect(systemConfigPage).not.toContain("upload.scan.clamav");

    expect(existsSync(routePath("../../router/routes/modules/config-center.ts"))).toBe(false);
    expect(existsSync(routePath("../../router/routes/modules/agent.ts"))).toBe(true);
    expect(existsSync(routePath("../../router/routes/modules/execution.ts"))).toBe(false);
    expect(existsSync(routePath("../../api/system/app-config.ts"))).toBe(true);
    expect(existsSync(routePath("../../api/agent/agent.ts"))).toBe(true);
    expect(existsSync(routePath("../system/app-config/index.vue"))).toBe(true);
    expect(existsSync(routePath("../data-integration/config/index.vue"))).toBe(true);
    expect(existsSync(routePath("../strategy/config/index.vue"))).toBe(true);
    expect(existsSync(routePath("../agent/node/index.vue"))).toBe(true);
    expect(existsSync(routePath("../agent/config/index.vue"))).toBe(false);
    expect(existsSync(routePath("../agent/workbench/index.vue"))).toBe(false);
    expect(existsSync(routePath("../agent/task/index.vue"))).toBe(false);
    expect(existsSync(routePath("../agent/shard/index.vue"))).toBe(false);

    const agentRoute = readSource("../../router/routes/modules/agent.ts");
    const appConfigApi = readSource("../../api/system/app-config.ts");
    const agentApi = readSource("../../api/agent/agent.ts");
    const appConfigPage = readSource("../system/app-config/index.vue");
    const appConfigTable = readSource("../system/app-config/components/app-config-table.vue");
    const dataIntegrationConfigPage = readSource("../data-integration/config/index.vue");
    const strategyConfigPage = readSource("../strategy/config/index.vue");
    const sharedSql = readSource("../../../../../apps/server/manifest/sql/shared.sql");

    expect(systemRoute).toContain('title: "应用配置"');
    expect(systemRoute).toContain('path: "/system/app-config"');
    expect(agentRoute).toContain('title: "Agent 管理"');
    expect(agentRoute).toContain('path: "/agent/node"');
    expect(agentRoute).not.toContain('path: "/agent/config"');
    expect(agentRoute).not.toContain('path: "/agent/workbench"');
    expect(agentRoute).not.toContain('path: "/agent/task"');
    expect(agentRoute).not.toContain('path: "/agent/shard"');
    expect(agentRoute).not.toContain('path: "/agent/field"');
    expect(dataIntegrationRoute).toContain('path: "/data-integration/config"');
    expect(dataIntegrationRoute).not.toContain('path: "/data-integration/agent"');
    expect(strategyRoute).toContain('path: "/strategy/config"');
    expect(appConfigApi).toContain('"/admin/app-config/list"');
    expect(appConfigApi).toContain('"/admin/app-config/edit"');
    expect(appConfigApi).toContain("configKey: string");
    expect(appConfigApi).not.toContain("appCode");
    expect(appConfigApi).not.toContain("namespace:");
    expect(appConfigApi).not.toContain("namespace?:");
    expect(appConfigApi).not.toContain("name:");
    expect(agentApi).toContain('"/admin/agent/list"');
    expect(agentApi).toContain('"/admin/agent/approve"');
    expect(agentApi).toContain('"/admin/agent/dispatch"');
    expect(agentApi).not.toContain('"/admin/agent/config"');
    expect(appConfigPage).toContain("<AppConfigTable");
    expect(appConfigTable).not.toContain("应用编码");
    expect(appConfigTable).not.toContain("命名空间");
    expect(appConfigTable).not.toContain("配置名称");
    expect(appConfigTable).toContain("配置键");
    expect(dataIntegrationConfigPage).not.toContain("app-code");
    expect(strategyConfigPage).not.toContain("app-code");
    expect(sharedSql).toContain("'auth.accessTokenExpireMinutes'");
    expect(sharedSql).toContain("'upload.localPath'");
    expect(sharedSql).toContain("'upload.s3.endpoint'");
    expect(sharedSql).toContain("CREATE TABLE shared.app_config");
    expect(sharedSql).toContain("uk_app_config_key ON shared.app_config USING btree (config_key)");
    expect(sharedSql).not.toContain("CREATE TABLE shared.config_center");
    expect(sharedSql).not.toContain("idx_config_center_app");
    expect(sharedSql).not.toContain("idx_config_center_namespace");
    expect(sharedSql).not.toContain("idx_config_center_tenant_id");
    expect(sharedSql).not.toContain("tenant_isolation_config_center");
    expect(sharedSql).toContain("'AppConfigManagement', '应用配置', '/system/app-config'");
    expect(sharedSql).toContain("'AgentManagement', 'Agent 管理', '/agent'");
    expect(sharedSql).toContain("'AgentNode', '节点管理', '/agent/node'");
    expect(sharedSql).not.toContain("'AgentConfig', '接入配置', '/agent/config'");
    expect(sharedSql).not.toContain("'AgentWorkbench', '工作台', '/agent/workbench'");
    expect(sharedSql).not.toContain("'AgentTask', '运行任务', '/agent/task'");
    expect(sharedSql).not.toContain("'AgentShard', '执行分片', '/agent/shard'");
    expect(sharedSql).not.toContain("'AgentField', '采集字段', '/agent/field'");
    expect(sharedSql).toContain("'DataIntegrationCleanFieldListButton', '查看采集字段'");
    expect(sharedSql).toContain("'system:app-config:list'");
    expect(sharedSql).toContain("'agent:list'");
    expect(sharedSql).toContain("'agent:approve'");
    expect(sharedSql).not.toContain("'agent:config:view'");
    expect(sharedSql).not.toContain("'agent:config:edit'");
    expect(sharedSql).not.toContain("'agent.auth.enrollTokens'");
    expect(sharedSql).not.toContain("'ConfigCenter', '配置中心', '/config-center'");
    expect(sharedSql).not.toContain("'/config-center/config'");
    expect(sharedSql).not.toContain("'config-center:config:list'");
    expect(sharedSql).not.toContain("病毒扫描");
    expect(sharedSql).not.toContain("ClamAV");
    expect(sharedSql).not.toContain("upload.scan.clamav");
  });
});

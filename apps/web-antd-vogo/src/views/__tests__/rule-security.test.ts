import { existsSync, readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";

import { describe, expect, it } from "vitest";

function sourcePath(relativePath: string) {
  return fileURLToPath(new URL(relativePath, import.meta.url));
}

function readSource(relativePath: string) {
  return readFileSync(sourcePath(relativePath), "utf8");
}

describe("rule engine and security detection pages", () => {
  it("registers top-level rule engine routes and admin api clients", () => {
    const systemRoute = readSource("../../router/routes/modules/system.ts");
    const ruleRoute = readSource("../../router/routes/modules/rule.ts");
    const ruleApi = readSource("../../api/rule/rule.ts");
    const securityApi = readSource("../../api/rule/security.ts");
    const rulePage = readSource("../../views/rule/list/index.vue");
    const workbenchPage = readSource("../../views/rule/workbench/index.vue");
    const securityPage = readSource("../../views/rule/security/index.vue");
    const dataSourcePage = readSource("../../views/rule/data-source/index.vue");
    const ingestTaskPage = readSource("../../views/rule/ingest-task/index.vue");
    const eventSchemaPage = readSource("../../views/rule/event-schema/index.vue");
    const logPage = readSource("../../views/rule/log/index.vue");
    const ingestLogPage = readSource("../../views/rule/ingest-log/index.vue");
    const outputLogPage = readSource("../../views/rule/output-log/index.vue");
    const eventQueuePage = readSource("../../views/rule/event-queue/index.vue");

    expect(systemRoute).not.toContain('path: "/system/rule"');
    expect(systemRoute).not.toContain('path: "/system/security"');
    expect(ruleRoute).toContain('name: "RuleEngine"');
    expect(ruleRoute).toContain('path: "/rule"');
    expect(ruleRoute).toContain('title: "规则引擎"');
    expect(ruleRoute).toContain('path: "/rule/workbench"');
    expect(ruleRoute).toContain('path: "/rule/list"');
    expect(ruleRoute).toContain('path: "/rule/field-template"');
    expect(ruleRoute).not.toContain('path: "/rule/event-schema"');
    expect(ruleRoute).toContain('path: "/rule/action"');
    expect(ruleRoute).toContain('path: "/rule/test"');
    expect(ruleRoute).toContain('path: "/rule/log"');
    expect(ruleRoute).toContain('path: "/rule/security"');
    expect(ruleRoute).toContain('path: "/rule/data-source"');
    expect(ruleRoute).toContain('path: "/rule/data-clean"');
    expect(ruleRoute).not.toContain('path: "/rule/output-source"');
    expect(ruleRoute).not.toContain('path: "/rule/output-route"');
    expect(ruleRoute).toContain('path: "/rule/ingest-log"');
    expect(ruleRoute).toContain('path: "/rule/output-log"');
    expect(ruleRoute).toContain('path: "/rule/event-queue"');
    expect(ruleRoute).toContain('title: "工作台"');
    expect(ruleRoute).toContain('title: "数据源"');
    expect(ruleRoute).toContain('title: "数据清洗"');
    expect(ruleRoute).toContain('title: "字段模板"');
    expect(ruleRoute).not.toContain('title: "数据集成"');
    expect(ruleRoute).not.toContain('title: "数据输出"');
    expect(ruleRoute.indexOf('path: "/rule/workbench"')).toBeLessThan(
      ruleRoute.indexOf('path: "/rule/data-source"'),
    );
    expect(ruleRoute.indexOf('path: "/rule/data-source"')).toBeLessThan(
      ruleRoute.indexOf('path: "/rule/data-clean"'),
    );

    expect(ruleApi).toContain('"/admin/rule/set/list"');
    expect(ruleApi).toContain('"/admin/rule/list"');
    expect(ruleApi).toContain('"/admin/rule/test"');
    expect(ruleApi).toContain('"/admin/rule/event-schema/list"');
    expect(ruleApi).toContain('"/admin/rule/event-schema/edit"');
    expect(ruleApi).toContain('"/admin/rule/event-schema/delete"');
    expect(ruleApi).toContain('"/admin/rule/event-schema/status"');
    expect(ruleApi).toContain('"/admin/rule/action/list"');
    expect(ruleApi).toContain('"/admin/rule/action/edit"');
    expect(ruleApi).toContain('"/admin/rule/action/delete"');
    expect(ruleApi).toContain('"/admin/rule/action/status"');
    expect(ruleApi).toContain('"/admin/rule/log/list"');
    expect(ruleApi).toContain('"/admin/rule/data-source/list"');
    expect(ruleApi).toContain('"/admin/rule/data-clean/list"');
    expect(ruleApi).toContain('"/admin/rule/data-clean/edit"');
    expect(ruleApi).toContain('"/admin/rule/output-source/list"');
    expect(ruleApi).not.toContain('"/admin/rule/output-route/list"');
    expect(ruleApi).not.toContain('"/admin/rule/output-route/edit"');
    expect(ruleApi).toContain('"/admin/rule/output-source/test"');
    expect(ruleApi).toContain('"/admin/rule/ingest-log/list"');
    expect(ruleApi).toContain('"/admin/rule/output-log/list"');
    expect(ruleApi).toContain('"/admin/rule/event-queue/list"');
    expect(ruleApi).toContain('"/admin/rule/event-queue/retry"');
    expect(ruleApi).toContain('"/admin/rule/runtime/stats"');
    expect(ruleApi).toContain("id: string;");
    expect(ruleApi).toContain("sourceId: string;");
    expect(ruleApi).toContain("sinkId: string;");
    expect(ruleApi).toContain("deleteRuleDataSourceApi(ids: string[])");
    expect(securityApi).toContain('"/admin/security/event/list"');
    expect(securityApi).toContain('"/admin/security/block-ip/list"');
    expect(securityApi).toContain('"/admin/security/account/unlock"');
    expect(securityApi).toContain('"/admin/security/stats"');

    expect(rulePage).toContain('defineOptions({ name: "RuleList" })');
    expect(rulePage).toContain("conditionGroups");
    expect(rulePage).toContain("generateConditionExpression");
    expect(rulePage).toContain("动作编排");
    expect(rulePage).toContain("conditionExpression");
    expect(rulePage).toContain("CEL");
    expect(rulePage).toContain("rule-editor-form");
    expect(rulePage).toContain("rule-basic-grid");
    expect(rulePage).toContain("rule-editor-sections");
    expect(rulePage).toContain("rule-editor-section");
    expect(rulePage).toContain("rule-section-header");
    expect(rulePage).toContain("rule-add-group");
    expect(rulePage).toContain("rule-add-condition");
    expect(rulePage).toContain("rule-add-action");
    expect(rulePage).toContain("字段条件与 CEL 表达式");
    expect(rulePage).toContain("命中后的授权动作队列");
    expect(rulePage).toContain("上下文样例与命中结果");
    expect(rulePage).toContain("condition-group-header");
    expect(rulePage).toContain("rule-full-item");
    expect(rulePage).toContain("action-row");
    expect(rulePage).toContain('title: "事件模型"');
    expect(rulePage).toContain('label="事件模型"');
    expect(rulePage).toContain("notContains");
    expect(rulePage).toContain("matches");
    expect(rulePage).toContain("between");
    expect(rulePage).toContain("lengthGte");
    expect(workbenchPage).toContain('defineOptions({ name: "RuleWorkbench" })');
    expect(workbenchPage).toContain("getRuleRuntimeStatsApi");
    expect(securityPage).toContain('defineOptions({ name: "SecurityDetection" })');
    expect(securityPage).toContain("攻击趋势");
    expect(securityPage).toContain("IP封禁");
    expect(dataSourcePage).toContain('defineOptions({ name: "RuleDataSource" })');
    expect(dataSourcePage).toContain("SourceKind");
    expect(dataSourcePage).toContain("getRuleOutputSourceListApi");
    expect(dataSourcePage).toContain("editRuleOutputSourceApi");
    expect(dataSourcePage).not.toContain("pageSize: 500");
    expect(dataSourcePage).toContain("用途");
    expect(dataSourcePage).toContain("输入");
    expect(dataSourcePage).toContain("输出");
    expect(dataSourcePage).toContain("Kafka");
    expect(dataSourcePage).toContain("认证模式");
    expect(dataSourcePage).toContain("SCRAM-SHA-256");
    expect(dataSourcePage).toContain("SCRAM-SHA-512");
    expect(dataSourcePage).toContain("OAuth Bearer");
    expect(dataSourcePage).toContain("mTLS");
    expect(dataSourcePage).toContain("S3");
    expect(dataSourcePage).toContain("Elasticsearch");
    expect(dataSourcePage).toContain("OpenSearch");
    expect(dataSourcePage).toContain("Splunk HEC");
    expect(dataSourcePage).toContain("HTTP");
    expect(dataSourcePage).toContain("Webhook");
    expect(dataSourcePage).toContain("AES 加密存储");
    expect(dataSourcePage).toContain("凭证方式");
    expect(dataSourcePage).toContain("云角色");
    expect(dataSourcePage).not.toContain('label="AccessKey" required');
    expect(dataSourcePage).not.toContain('label="SecretKey" required');
    expect(dataSourcePage).not.toContain("默认事件模型");
    expect(dataSourcePage).not.toContain("form.eventType");
    expect(dataSourcePage).not.toContain("配置 JSON");
    expect(ingestTaskPage).toContain('defineOptions({ name: "RuleDataClean" })');
    expect(ingestTaskPage).toContain("topic");
    expect(ingestTaskPage).toContain("bucket");
    expect(ingestTaskPage).not.toContain('label="事件模型"');
    expect(ingestTaskPage).not.toContain("继承所选数据源");
    expect(ingestTaskPage).toContain("接入数据中的 eventType");
    expect(ingestTaskPage).not.toContain("配置 JSON");
    expect(ingestTaskPage).not.toContain("批量条数");
    expect(ingestTaskPage).not.toContain("maxMessages");
    expect(ingestTaskPage).not.toContain("pollTimeoutSeconds");
    expect(ingestTaskPage).toContain("最小读取字节");
    expect(ingestTaskPage).toContain("最大读取字节");
    expect(ingestTaskPage).toContain("最大等待秒数");
    expect(ingestTaskPage).toContain("数据清洗配置");
    expect(ingestTaskPage).toContain("editorStepItems");
    expect(ingestTaskPage).toContain("currentEditorStep");
    expect(ingestTaskPage).toContain("handleEditorNext");
    expect(ingestTaskPage).toContain("handleEditorPrev");
    expect(ingestTaskPage).toContain('title: "集成"');
    expect(ingestTaskPage).toContain('title: "清洗"');
    expect(ingestTaskPage).toContain('title: "输出"');
    expect(ingestTaskPage).toContain("下一步");
    expect(ingestTaskPage).toContain("上一步");
    expect(ingestTaskPage).toContain("完成");
    expect(ingestTaskPage).toContain("关闭时不执行任何清洗步骤");
    expect(ingestTaskPage).toContain("输入配置");
    expect(ingestTaskPage).toContain("数据清洗");
    expect(ingestTaskPage).toContain("字段清洗");
    expect(ingestTaskPage).toContain("fieldCleanRows");
    expect(ingestTaskPage).toContain("buildFieldCleanSteps");
    expect(ingestTaskPage).toContain("原始字段");
    expect(ingestTaskPage).toContain("字段名称");
    expect(ingestTaskPage).toContain("字段类型");
    expect(ingestTaskPage).toContain("清洗功能");
    expect(ingestTaskPage).toContain("添加字段");
    expect(ingestTaskPage).toContain("字段模板");
    expect(ingestTaskPage).toContain("getRuleEventSchemaListApi");
    expect(ingestTaskPage).toContain("trim");
    expect(ingestTaskPage).toContain("to_int");
    expect(ingestTaskPage).toContain("regex_replace");
    expect(ingestTaskPage).toContain("mask");
    expect(ingestTaskPage).not.toContain("添加清洗步骤");
    expect(ingestTaskPage).toContain("输出配置");
    expect(ingestTaskPage).toContain("添加下游");
    expect(ingestTaskPage).toContain("output_sink");
    expect(ingestTaskPage).toContain("rule_engine");
    expect(ingestTaskPage).toContain("sinkCode");
    expect(ingestTaskPage).toContain("getRuleOutputSourceListApi");
    expect(ingestTaskPage).toContain("outputSourceOptions");
    expect(ingestTaskPage).not.toContain("getRuleOutputRouteListApi");
    expect(ingestTaskPage).not.toContain("routeCode");
    expect(ingestTaskPage).toContain("target.config");
    expect(ingestTaskPage).toContain("buildDefaultDispatchTargetConfig");
    expect(ingestTaskPage).toContain("输出 Topic");
    expect(ingestTaskPage).toContain("输出 Index");
    expect(ingestTaskPage).toContain("Object Key");
    expect(ingestTaskPage).toContain("selectedRowKeys");
    expect(ingestTaskPage).toContain("rowSelection");
    expect(ingestTaskPage).toContain("批量启用");
    expect(ingestTaskPage).toContain("批量停用");
    expect(ingestTaskPage).toContain("批量删除");
    expect(ingestTaskPage).toContain("一键启用");
    expect(ingestTaskPage).toContain("一键停用");
    expect(ingestTaskPage).toContain("一键删除");
    expect(ingestTaskPage).toContain("searchForm.topic");
    expect(ingestTaskPage).toContain("searchForm.groupId");
    expect(ingestTaskPage).toContain("searchForm.broker");
    expect(ingestTaskPage).toContain("searchForm.username");
    expect(ingestTaskPage).toContain("searchForm.bucket");
    expect(ingestTaskPage).toContain("searchForm.prefix");
    expect(ingestTaskPage).toContain("searchForm.path");
    expect(ingestTaskPage).toContain("sourceFilterOptions");
    expect(ingestTaskPage).toContain("handleResetSearch");
    expect(ingestTaskPage).toContain("rule-ingest-search-grid");
    expect(ingestTaskPage).toContain("rule-ingest-search-actions");
    expect(ingestTaskPage).toContain("rule-ingest-action-bar");
    expect(ingestTaskPage).toContain("rule-ingest-bulk-actions");
    expect(ingestTaskPage).toContain("rule-ingest-create-action");
    expect(ingestTaskPage.indexOf("rule-ingest-search-grid")).toBeLessThan(
      ingestTaskPage.indexOf("rule-ingest-action-bar"),
    );
    const ingestTaskSearchGrid = ingestTaskPage.slice(
      ingestTaskPage.indexOf("rule-ingest-search-grid"),
    );
    expect(ingestTaskSearchGrid).toContain("xl:grid-cols-6");
    expect(ingestTaskSearchGrid.indexOf('click="handleSearch"')).toBeLessThan(
      ingestTaskSearchGrid.indexOf('click="handleResetSearch"'),
    );
    expect(ingestTaskSearchGrid.indexOf('click="handleSearch"')).toBeGreaterThan(
      ingestTaskSearchGrid.indexOf("searchForm.path"),
    );
    const ingestTaskActionBar = ingestTaskPage.slice(
      ingestTaskPage.indexOf("rule-ingest-action-bar"),
    );
    expect(ingestTaskActionBar).toContain("justify-between");
    expect(ingestTaskActionBar.indexOf("rule-ingest-bulk-actions")).toBeLessThan(
      ingestTaskActionBar.indexOf("rule-ingest-create-action"),
    );
    expect(ingestTaskActionBar.indexOf("新增数据清洗")).toBeGreaterThan(
      ingestTaskActionBar.indexOf("一键删除"),
    );
    expect(ruleApi).toContain("RuleApi.IngestTaskStatusParams");
    expect(ruleApi).toContain("RuleApi.IngestTaskDeleteParams");
    expect(ruleApi).toContain("topic?: string");
    expect(ruleApi).toContain("username?: string");
    expect(ingestLogPage).toContain('defineOptions({ name: "RuleIngestLog" })');
    expect(ingestLogPage).toContain("getRuleIngestLogListApi");
    expect(outputLogPage).toContain('defineOptions({ name: "RuleOutputLog" })');
    expect(outputLogPage).toContain("getRuleOutputLogListApi");
    expect(eventQueuePage).toContain('defineOptions({ name: "RuleEventQueue" })');
    expect(eventQueuePage).toContain("retryRuleEventQueueApi");
    expect(eventSchemaPage).toContain("handleEdit");
    expect(eventSchemaPage).toContain('defineOptions({ name: "RuleFieldTemplate" })');
    expect(eventSchemaPage).toContain("字段模板");
    expect(eventSchemaPage).toContain("字段列表");
    expect(eventSchemaPage).toContain('title="字段模板配置"');
    expect(eventSchemaPage).toContain('label="模板编码"');
    expect(logPage).toContain('title: "事件模型"');
    expect(logPage).toContain('label="事件模型"');
    expect(readSource("../../views/rule/action/index.vue")).toContain("handleEdit");
    expect(readSource("../../views/rule/action/index.vue")).toContain("执行器类型");

    expect(existsSync(sourcePath("../../api/system/rule.ts"))).toBe(false);
    expect(existsSync(sourcePath("../../api/system/security.ts"))).toBe(false);
    expect(existsSync(sourcePath("../../views/rule/output-source/index.vue"))).toBe(false);
    expect(existsSync(sourcePath("../../views/rule/output-route/index.vue"))).toBe(false);
  });
});

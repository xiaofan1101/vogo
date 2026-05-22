# 数据清洗与多目标输出 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 将原“数据集成”升级为“数据清洗”任务，在同一个任务中配置输入读取、清洗流水线和多个输出下游，并扩展 S3、Elasticsearch、OpenSearch、Splunk 数据输出。

**Architecture:** 数据源继续只保存输入/输出连接配置；数据清洗任务保存读取配置、清洗配置和输出配置。执行链路改为“读取原始 payload -> 清洗 -> 系统字段覆盖 -> 按目标 fan-out 到规则引擎和多个输出数据源”，规则引擎只是可选下游之一。不再保留独立“数据输出任务”菜单。

**Tech Stack:** GoFrame 后端、PostgreSQL JSONB 初始化 SQL、Vue 3 + TypeScript + Ant Design Vue 前端、Vitest、Go test。

---

### Task 1: 后端数据模型与 SQL 当前态

**Files:**

- Modify: `apps/server/api/admin/v1/rule.go`
- Modify: `apps/server/manifest/sql/shared.sql`
- Modify: `apps/server/internal/cmd/init_sql_test.go`
- Test: `apps/server/internal/service/rule_engine_test.go`

- [ ] **Step 1: Write failing tests**
  - 断言 `DataIntegrationCleanTaskItem` / `DataIntegrationCleanTaskEditReq` 暴露 `CleanEnabled`、`CleanConfig`、`CleanErrorPolicy`、`DispatchConfig`。
  - 断言初始化 SQL 中 `shared.sys_data_integration_clean_task` 包含对应列。
  - 断言 `sys_data_integration_output_source` 支持 `s3`、`elasticsearch`、`opensearch`、`splunk`。

- [ ] **Step 2: Run failing tests**
  - `cd apps/server && go test ./internal/service -run 'TestRuleIngest|TestRuleOutput|TestRuleClean'`
  - `cd apps/server && go test ./internal/cmd -run TestInitSQL`

- [ ] **Step 3: Implement API and SQL fields**
  - `sys_data_integration_clean_task` 新增：
    - `clean_enabled boolean DEFAULT false NOT NULL`
    - `clean_config jsonb DEFAULT '{}'::jsonb NOT NULL`
    - `clean_error_policy character varying(16) DEFAULT 'skip' NOT NULL`
    - `dispatch_config jsonb DEFAULT '{"targets":[{"type":"rule_engine","enabled":true}],"mode":"parallel","failurePolicy":"continue"}'::jsonb NOT NULL`
  - API item/edit req/res 同步字段。

### Task 2: 清洗流水线

**Files:**

- Create: `apps/server/internal/service/rule_cleaner.go`
- Test: `apps/server/internal/service/rule_cleaner_test.go`

- [ ] **Step 1: Write failing cleaner tests**
  - 字段重命名、删除、默认值、类型转换、trim、正则替换、JSON 解析、脱敏、条件丢弃、设置事件模型。
  - 系统字段 `tenantId/sourceCode/sourceType/ingestTaskId/eventId` 不允许被用户清洗结果伪造，最终由系统覆盖。

- [ ] **Step 2: Implement minimal cleaner**
  - 实现白名单步骤：`rename`、`remove`、`default`、`to_string`、`to_int`、`to_float`、`to_bool`、`trim`、`regex_replace`、`parse_json`、`mask`、`drop_if`、`set_event_type`、`set_field`。
  - 条件使用现有 CEL 编译执行路径，失败返回清洗错误。

### Task 3: 多目标分发执行

**Files:**

- Modify: `apps/server/internal/service/rule_connectors.go`
- Modify: `apps/server/internal/service/rule.go`
- Test: `apps/server/internal/service/rule_engine_test.go`

- [ ] **Step 1: Write failing dispatch tests**
  - 清洗后 payload 可只进入规则引擎。
  - 清洗后 payload 可只进入输出数据源。
  - 清洗后 payload 可 fan-out 到规则引擎和多个输出数据源。
  - 单个输出失败时默认 `continue`，其他目标继续执行并写日志。

- [ ] **Step 2: Implement dispatch**
  - 将 `publishDataIntegrationPayloads` 拆成清洗、系统 enrich、dispatch 三步。
  - 增加 `dispatchCleanedPayload`，支持 `rule_engine` 和多个 `output_source`。
  - 接入日志记录清洗状态和分发摘要。

### Task 4: 输出连接器扩展

**Files:**

- Modify: `apps/server/internal/service/rule.go`
- Test: `apps/server/internal/service/rule_engine_test.go`

- [ ] **Step 1: Write failing output tests**
  - `isAllowedDataIntegrationOutputSourceType` 接受 `s3/elasticsearch/opensearch/splunk`。
  - 校验 S3、ES、OpenSearch、Splunk HEC 配置。

- [ ] **Step 2: Implement output senders**
  - S3：写 JSON 对象。
  - Elasticsearch/OpenSearch：HTTP bulk 或单条 index。
  - Splunk：HEC `/services/collector/event` 投递。

### Task 5: 前端数据清洗配置

**Files:**

- Modify: `apps/web-antd-vogo/src/api/rule/rule.ts`
- Modify: `apps/web-antd-vogo/src/views/rule/ingest-task/index.vue`
- Test: `apps/web-antd-vogo/src/views/__tests__/rule-security.test.ts`

- [ ] **Step 1: Write failing frontend test**
  - 断言数据清洗配置包含“输入配置”“数据清洗”“输出配置”“添加清洗步骤”“进入规则引擎”“输出数据源”。

- [ ] **Step 2: Implement UI**
  - 弹窗增加可视化分区：基本信息、输入配置、数据清洗、输出配置。
  - 清洗步骤可视化配置，输出配置支持选择多个输出数据源，并覆盖 topic/index/key 等目标参数。

### Task 6: 前端输出数据源类型

**Files:**

- Modify: `apps/web-antd-vogo/src/views/rule/data-source/index.vue`
- Test: `apps/web-antd-vogo/src/views/__tests__/rule-security.test.ts`

- [ ] **Step 1: Write failing frontend test**
  - 断言数据输出支持 S3、Elasticsearch、OpenSearch、Splunk。

- [ ] **Step 2: Implement UI**
  - 数据源页面增加输出类型可视化配置。
  - 数据清洗页面按输出源类型展示 Kafka/S3/ES/OpenSearch/Splunk/HTTP/飞书等任务级输出配置。

### Task 7: Final Verification

- [ ] Run: `cd apps/server && go test ./...`
- [ ] Run: `pnpm --filter @vben/web-antd-vogo exec vitest run src/views/__tests__/rule-security.test.ts`
- [ ] Run: `pnpm -F @vben/web-antd-vogo run typecheck`
- [ ] Run: `git diff --check`

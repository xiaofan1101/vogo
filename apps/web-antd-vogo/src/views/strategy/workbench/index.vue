<script lang="ts" setup>
import { computed, onMounted, ref } from "vue";

import {
  type DataIntegrationApi,
  getDataIntegrationFieldTemplateListApi,
} from "#/api/data-integration/data-integration";
import {
  getStrategyActionListApi,
  getStrategyListApi,
  getStrategyLogListApi,
  getStrategyRuntimeStatsApi,
  getStrategySetListApi,
  type StrategyApi,
} from "#/api/strategy/strategy";
import { getSecurityStatsApi, type SecurityApi } from "#/api/strategy/security";

defineOptions({ name: "StrategyWorkbench" });

const loading = ref(false);
const sets = ref<StrategyApi.StrategySetItem[]>([]);
const rules = ref<StrategyApi.Item[]>([]);
const logs = ref<StrategyApi.LogItem[]>([]);
const schemas = ref<DataIntegrationApi.FieldTemplateItem[]>([]);
const actions = ref<StrategyApi.ActionDefinition[]>([]);
const runtimeStats = ref<StrategyApi.RuntimeStats>({
  failedEvents: 0,
  failedOutputs: 0,
  pendingEvents: 0,
  todayIngest: 0,
});
const securityStats = ref<SecurityApi.Stats>({
  attackTrend: [],
  blockedIps: 0,
  highRiskEvents: 0,
  lockedAccounts: 0,
  openEvents: 0,
});

const enabledRules = computed(() => rules.value.filter((item) => item.status === 1).length);
const enabledSets = computed(() => sets.value.filter((item) => item.status === 1).length);

async function loadData() {
  loading.value = true;
  try {
    const [setRes, ruleRes, logRes, schemaRes, actionRes, statsRes, runtimeRes] = await Promise.all(
      [
        getStrategySetListApi({ page: 1, pageSize: 100 }),
        getStrategyListApi({ page: 1, pageSize: 100 }),
        getStrategyLogListApi({ page: 1, pageSize: 8 }),
        getDataIntegrationFieldTemplateListApi(),
        getStrategyActionListApi(),
        getSecurityStatsApi(7),
        getStrategyRuntimeStatsApi(),
      ],
    );
    sets.value = setRes.items;
    rules.value = ruleRes.items;
    logs.value = logRes.items;
    schemas.value = schemaRes;
    actions.value = actionRes;
    securityStats.value = statsRes;
    runtimeStats.value = runtimeRes;
  } finally {
    loading.value = false;
  }
}

onMounted(loadData);
</script>

<template>
  <div class="p-4" :class="{ 'opacity-70': loading }">
    <a-row :gutter="16" class="mb-4">
      <a-col :span="6">
        <a-card><a-statistic :value="enabledSets" title="启用策略集" /></a-card>
      </a-col>
      <a-col :span="6">
        <a-card><a-statistic :value="enabledRules" title="启用策略" /></a-card>
      </a-col>
      <a-col :span="6">
        <a-card><a-statistic :value="securityStats.openEvents" title="待处理安全事件" /></a-card>
      </a-col>
      <a-col :span="6">
        <a-card><a-statistic :value="securityStats.blockedIps" title="IP 封禁" /></a-card>
      </a-col>
    </a-row>

    <a-row :gutter="16">
      <a-col :span="12">
        <a-card title="策略集">
          <a-list :data-source="sets" size="small">
            <template #renderItem="{ item }">
              <a-list-item>
                <a-list-item-meta :description="item.remark">
                  <template #title>{{ item.name }} / {{ item.scene }}</template>
                </a-list-item-meta>
                <a-tag :color="item.status === 1 ? 'green' : 'default'">
                  {{ item.status === 1 ? "启用" : "停用" }}
                </a-tag>
              </a-list-item>
            </template>
          </a-list>
        </a-card>
      </a-col>
      <a-col :span="12">
        <a-card title="最近执行">
          <a-list :data-source="logs" size="small">
            <template #renderItem="{ item }">
              <a-list-item>
                <span>{{ item.eventType }}</span>
                <a-tag :color="item.matched ? 'green' : 'default'">
                  {{ item.matched ? "命中" : "未命中" }}
                </a-tag>
                <span>{{ item.createdAt }}</span>
              </a-list-item>
            </template>
          </a-list>
        </a-card>
      </a-col>
    </a-row>

    <a-card class="mt-4" title="能力覆盖">
      <a-space wrap>
        <a-tag color="blue">事件模型 {{ schemas.length }}</a-tag>
        <a-tag color="purple">动作白名单 {{ actions.length }}</a-tag>
        <a-tag color="cyan">今日接入 {{ runtimeStats.todayIngest }}</a-tag>
        <a-tag color="blue">待处理事件 {{ runtimeStats.pendingEvents }}</a-tag>
        <a-tag color="red">失败事件 {{ runtimeStats.failedEvents }}</a-tag>
        <a-tag color="volcano">输出失败 {{ runtimeStats.failedOutputs }}</a-tag>
        <a-tag color="red">高危事件 {{ securityStats.highRiskEvents }}</a-tag>
        <a-tag color="orange">账号锁定 {{ securityStats.lockedAccounts }}</a-tag>
      </a-space>
    </a-card>
  </div>
</template>

<script setup lang="ts">
import type { APIUsage } from '#/api/open-api';

import { computed, ref, watch } from 'vue';
import { useRouter } from 'vue-router';

import { useAccess } from '@vben/access';

import { getAPIUsageApi } from '#/api/open-api';
import { $t } from '#/locales';
import { interfaceNow } from '#/utils/interface-time';

import { usageRange, usageTotals } from './app-usage';

const props = defineProps<{ apiName: (code: string) => string; appId: string; appName: string }>();
const { hasAccessByCodes } = useAccess();
const router = useRouter();
const t = (key: string) => $t(`api-management.${key}`);
const days = ref(30);
const loading = ref(false);
const rows = ref<APIUsage[]>([]);
const canViewLogs = computed(() => hasAccessByCodes(['open-api:log:list']));
const totals = computed(() => usageTotals(rows.value));
const columns = computed(() => [
  { dataIndex: 'statDate', title: t('statDate'), width: 120 },
  { key: 'api', title: t('apiName'), width: 200 },
  { dataIndex: 'total', title: t('usageTotal'), width: 100 },
  { dataIndex: 'ok', title: t('callResults.ok'), width: 100 },
  { dataIndex: 'denied', title: t('callResults.denied'), width: 100 },
  { dataIndex: 'limited', title: t('callResults.limited'), width: 100 },
  { dataIndex: 'error', title: t('callResults.error'), width: 100 },
  { dataIndex: 'avgDurationMs', title: t('avgDurationMs'), width: 120 },
]);
let loadVersion = 0;

async function load() {
  const version = ++loadVersion;
  loading.value = true;
  try {
    const range = usageRange(interfaceNow(), days.value);
    const { items } = await getAPIUsageApi({ appId: props.appId, ...range });
    if (version === loadVersion) rows.value = items;
  } finally {
    if (version === loadVersion) loading.value = false;
  }
}
function viewLogs() {
  void router.push({
    path: '/api-management/logs',
    query: { appId: props.appId, appName: props.appName },
  });
}
watch([() => props.appId, days], () => void load(), { immediate: true });
</script>
<template>
  <div>
    <div class="mb-3 flex flex-wrap items-center justify-between gap-2">
      <a-radio-group v-model:value="days" button-style="solid" size="small">
        <a-radio-button v-for="value in [7, 30, 90]" :key="value" :value="value">
          {{ $t('api-management.usageDays', { days: value }) }}
        </a-radio-button>
      </a-radio-group>
      <a-button v-if="canViewLogs" size="small" @click="viewLogs">{{ t('viewCallLogs') }}</a-button>
    </div>
    <a-alert class="mb-3" type="info" show-icon :message="t('usageHelp')" />
    <a-row class="mb-3" :gutter="12">
      <a-col
        v-for="key in ['total', 'ok', 'denied', 'limited', 'error'] as const"
        :key="key"
        :span="4"
      >
        <a-statistic
          :title="key === 'total' ? t('usageTotal') : t(`callResults.${key}`)"
          :value="totals[key]"
        />
      </a-col>
    </a-row>
    <a-table
      :columns="columns"
      :data-source="rows"
      :loading="loading"
      :pagination="{ pageSize: 20 }"
      :row-key="(row: APIUsage) => `${row.statDate}-${row.apiCode}`"
      :scroll="{ x: 'max-content' }"
      size="small"
    >
      <template #bodyCell="{ column, record }">
        <template v-if="column.key === 'api'">{{ apiName(record.apiCode) }}</template>
      </template>
    </a-table>
  </div>
</template>

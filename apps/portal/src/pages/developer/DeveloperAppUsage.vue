<script lang="ts" setup>
import type { DeveloperCallLog, DeveloperUsage } from '../../api';

import { computed, ref, watch } from 'vue';

import { getDeveloperLogsApi, getDeveloperUsageApi } from '../../api';
import { developerCopy as d } from '../../copy';
import { formatLocalDateTime } from '../../time-text';
import { errorText, usageRange, usageTotals } from './developer';

defineOptions({ name: 'PortalDeveloperAppUsage' });

const props = defineProps<{ apiName: (code: string) => string; appId: string }>();
const emit = defineEmits<{ failed: [message: string] }>();

const USAGE_DAYS = 30;
const LOG_PAGE_SIZE = 20;
const usage = ref<DeveloperUsage[]>([]);
const logs = ref<DeveloperCallLog[]>([]);
const logPage = ref(1);
const hasMoreLogs = ref(false);
const loadingLogs = ref(false);
const totals = computed(() => usageTotals(usage.value));
const totalKeys = ['total', 'ok', 'denied', 'limited', 'error'] as const;
const reasons: Record<string, string> = d.denyReasons;
const reasonText = (reason: string) => (reason ? reasons[reason] || reason : '—');

async function loadUsage() {
  try {
    const { items } = await getDeveloperUsageApi({
      appId: props.appId,
      ...usageRange(new Date(), USAGE_DAYS),
    });
    usage.value = items;
  } catch (error) {
    emit('failed', errorText(error));
  }
}
async function loadLogs(page: number) {
  loadingLogs.value = true;
  try {
    const { items, total } = await getDeveloperLogsApi({
      appId: props.appId,
      page,
      pageSize: LOG_PAGE_SIZE,
    });
    logs.value = page === 1 ? items : [...logs.value, ...items];
    logPage.value = page;
    hasMoreLogs.value = page * LOG_PAGE_SIZE < total;
  } catch (error) {
    emit('failed', errorText(error));
  } finally {
    loadingLogs.value = false;
  }
}
watch(
  () => props.appId,
  () => {
    void loadUsage();
    void loadLogs(1);
  },
  { immediate: true },
);
</script>

<template>
  <section class="developer-section">
    <h2>{{ d.usage }}</h2>
    <p class="developer-muted">{{ d.usageHelp }}</p>
    <div class="member-metrics developer-metrics">
      <span v-for="key in totalKeys" :key="key">
        <small>{{ key === 'total' ? d.usageTotal : d.callResults[key] }}</small>
        <strong>{{ totals[key] }}</strong>
      </span>
    </div>
    <h2>{{ d.callLogs }}</h2>
    <p class="developer-muted">{{ d.callLogHelp }}</p>
    <div class="data-table developer-logs">
      <div class="table-row table-head">
        <span>{{ d.calledAt }}</span>
        <span>{{ d.api }}</span>
        <span>{{ d.callResult }}</span>
        <span>{{ d.denyReason }}</span>
        <span>{{ d.clientIp }}</span>
      </div>
      <div v-for="log in logs" :key="log.id" class="table-row">
        <span>{{ formatLocalDateTime(log.createdAt) }}</span>
        <span>{{ apiName(log.apiCode) }}</span>
        <span>{{ d.callResults[log.result] }}</span>
        <span>{{ reasonText(log.reason) }}</span>
        <span dir="ltr">{{ log.clientIp || '—' }}</span>
      </div>
      <p v-if="logs.length === 0 && !loadingLogs">{{ d.logsEmpty }}</p>
    </div>
    <button
      v-if="hasMoreLogs"
      class="secondary-btn"
      :disabled="loadingLogs"
      type="button"
      @click="loadLogs(logPage + 1)"
    >
      {{ d.loadMore }}
    </button>
  </section>
</template>

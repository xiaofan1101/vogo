<script lang="ts" setup>
import { computed, onMounted, reactive, ref } from 'vue';

import { getPlatformAuditListApi, type PlatformAuditApi } from '#/api/platform/audit';
import BusinessDataView from '#/components/business-data-view.vue';
import HistoryRangePicker from '#/components/history-range-picker.vue';
import { $t } from '#/locales';
import { getInclusiveFilterRange } from '#/utils/list-filters';

defineOptions({ name: 'PlatformAudit' });

const loading = ref(false);
const items = ref<PlatformAuditApi.Item[]>([]);
const total = ref(0);
const detailOpen = ref(false);
const detailRecord = ref<PlatformAuditApi.Item>();
const filters = reactive({
  action: '',
  module: '',
  targetId: '',
  traceId: '',
});
const pagination = reactive({
  current: 1,
  pageSize: 10,
});
const range = ref<[string, string]>();

const columns = computed(() => [
  { dataIndex: 'module', title: $t('tenant.audit.module'), width: 120 },
  { dataIndex: 'action', title: $t('tenant.audit.action'), width: 120 },
  { dataIndex: 'targetId', title: $t('tenant.audit.target'), width: 160 },
  { dataIndex: 'actorName', title: $t('tenant.audit.actor'), width: 140 },
  { dataIndex: 'traceId', title: 'TraceId', width: 180 },
  { dataIndex: 'createdAt', title: $t('tenant.common.time'), width: 180 },
  { fixed: 'right' as const, key: 'action', title: $t('tenant.common.actions'), width: 90 },
]);

async function loadList() {
  loading.value = true;
  try {
    const [beginTime, endTime] = getInclusiveFilterRange(range.value) || [];
    const res = await getPlatformAuditListApi({
      ...filters,
      beginTime,
      endTime,
      page: pagination.current,
      pageSize: pagination.pageSize,
    });
    items.value = res.items;
    total.value = res.total;
  } finally {
    loading.value = false;
  }
}

function handleSearch() {
  pagination.current = 1;
  loadList();
}

function handleReset() {
  filters.action = '';
  filters.module = '';
  filters.targetId = '';
  filters.traceId = '';
  range.value = undefined;
  handleSearch();
}

function formatJson(value: string) {
  try {
    return JSON.stringify(JSON.parse(value || '{}'), null, 2);
  } catch {
    return value || '{}';
  }
}

function handleDetail(record: Record<string, any>) {
  detailRecord.value = record as PlatformAuditApi.Item;
  detailOpen.value = true;
}

onMounted(loadList);
</script>

<template>
  <BusinessDataView :title="$t('tenant.audit.title')">
    <template #search>
      <a-form layout="inline" @submit.prevent="handleSearch">
        <a-form-item :label="$t('tenant.audit.module')">
          <a-input v-model:value="filters.module" allow-clear placeholder="tenant" />
        </a-form-item>
        <a-form-item :label="$t('tenant.audit.action')">
          <a-input v-model:value="filters.action" allow-clear placeholder="edit" />
        </a-form-item>
        <a-form-item :label="$t('tenant.audit.target')">
          <a-input
            v-model:value="filters.targetId"
            allow-clear
            :placeholder="$t('tenant.audit.targetPlaceholder')"
          />
        </a-form-item>
        <a-form-item label="TraceId">
          <a-input v-model:value="filters.traceId" allow-clear placeholder="traceId" />
        </a-form-item>
        <a-form-item :label="$t('tenant.common.time')">
          <HistoryRangePicker v-model:value="range" />
        </a-form-item>
        <a-form-item>
          <a-button type="primary" html-type="submit">{{ $t('common.search') }}</a-button>
          <a-button class="ml-2" @click="handleReset">{{ $t('common.reset') }}</a-button>
        </a-form-item>
      </a-form>
    </template>
    <a-table
      :scroll="{ x: 'max-content' }"
      :columns="columns"
      :data-source="items"
      :loading="loading"
      :pagination="{
        current: pagination.current,
        pageSize: pagination.pageSize,
        total,
        showSizeChanger: true,
      }"
      row-key="id"
      @change="
        (p: any) => {
          pagination.current = p.current || 1;
          pagination.pageSize = p.pageSize || 10;
          loadList();
        }
      "
    >
      <template #bodyCell="{ column, record }">
        <template v-if="column.dataIndex === 'action'">
          <a-tag color="blue">{{ record.action }}</a-tag>
        </template>
        <template v-if="column.dataIndex === 'traceId'">
          <span class="font-mono text-xs">{{ record.traceId || '-' }}</span>
        </template>
        <template v-if="column.key === 'action'">
          <a-button size="small" type="link" @click="handleDetail(record)">
            {{ $t('tenant.audit.detail') }}
          </a-button>
        </template>
      </template>
    </a-table>

    <a-modal
      v-model:open="detailOpen"
      :footer="null"
      :title="$t('tenant.audit.detailTitle')"
      width="760px"
    >
      <a-descriptions :column="2" bordered size="small">
        <a-descriptions-item :label="$t('tenant.audit.module')">
          {{ detailRecord?.module }}
        </a-descriptions-item>
        <a-descriptions-item :label="$t('tenant.audit.action')">
          {{ detailRecord?.action }}
        </a-descriptions-item>
        <a-descriptions-item :label="$t('tenant.audit.target')">
          {{ detailRecord?.targetId }}
        </a-descriptions-item>
        <a-descriptions-item :label="$t('tenant.audit.actor')">
          {{ detailRecord?.actorName }}
        </a-descriptions-item>
        <a-descriptions-item label="TraceId" :span="2">
          {{ detailRecord?.traceId || '-' }}
        </a-descriptions-item>
      </a-descriptions>
      <div class="mt-4 grid grid-cols-1 sm:grid-cols-2 gap-4">
        <div>
          <div class="mb-2 font-medium">{{ $t('tenant.audit.before') }}</div>
          <pre class="max-h-80 overflow-auto rounded bg-gray-50 p-3 text-xs">{{
            formatJson(detailRecord?.beforeData || '{}')
          }}</pre>
        </div>
        <div>
          <div class="mb-2 font-medium">{{ $t('tenant.audit.after') }}</div>
          <pre class="max-h-80 overflow-auto rounded bg-gray-50 p-3 text-xs">{{
            formatJson(detailRecord?.afterData || '{}')
          }}</pre>
        </div>
      </div>
    </a-modal>
  </BusinessDataView>
</template>

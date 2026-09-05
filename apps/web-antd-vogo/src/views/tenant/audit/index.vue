<script lang="ts" setup>
import { computed, onMounted, reactive, ref } from 'vue';

import { Page } from '@vben/common-ui';

import { Button, Card, DatePicker, Form, Input, Space, Table, Tag } from 'ant-design-vue';

import { getPlatformAuditListApi, type PlatformAuditApi } from '#/api/platform/audit';
import { $t } from '#/locales';
import { createHistoryDateRangePresets } from '#/utils/date-picker-presets';

defineOptions({ name: 'PlatformAudit' });

const historyDateRangePresets = computed(() => createHistoryDateRangePresets());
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
    const res = await getPlatformAuditListApi({
      ...filters,
      beginTime: range.value?.[0],
      endTime: range.value?.[1],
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
  <Page auto-content-height :title="$t('tenant.audit.title')">
    <Card :bordered="false" class="mb-4" size="small">
      <Form layout="inline">
        <Form.Item :label="$t('tenant.audit.module')">
          <Input v-model:value="filters.module" allow-clear placeholder="tenant" />
        </Form.Item>
        <Form.Item :label="$t('tenant.audit.action')">
          <Input v-model:value="filters.action" allow-clear placeholder="edit" />
        </Form.Item>
        <Form.Item :label="$t('tenant.audit.target')">
          <Input
            v-model:value="filters.targetId"
            allow-clear
            :placeholder="$t('tenant.audit.targetPlaceholder')"
          />
        </Form.Item>
        <Form.Item label="TraceId">
          <Input v-model:value="filters.traceId" allow-clear placeholder="traceId" />
        </Form.Item>
        <Form.Item :label="$t('tenant.common.time')">
          <DatePicker.RangePicker
            v-model:value="range"
            :presets="historyDateRangePresets"
            value-format="YYYY-MM-DD HH:mm:ss"
          />
        </Form.Item>
        <Form.Item>
          <Space>
            <Button type="primary" @click="handleSearch">{{ $t('tenant.common.query') }}</Button>
            <Button @click="handleReset">{{ $t('tenant.common.reset') }}</Button>
          </Space>
        </Form.Item>
      </Form>
    </Card>

    <Card :bordered="false" size="small">
      <Table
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
            <Tag color="blue">{{ record.action }}</Tag>
          </template>
          <template v-if="column.dataIndex === 'traceId'">
            <span class="font-mono text-xs">{{ record.traceId || '-' }}</span>
          </template>
          <template v-if="column.key === 'action'">
            <Button size="small" type="link" @click="handleDetail(record)">
              {{ $t('tenant.audit.detail') }}
            </Button>
          </template>
        </template>
      </Table>
    </Card>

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
      <div class="mt-4 grid grid-cols-2 gap-4">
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
  </Page>
</template>

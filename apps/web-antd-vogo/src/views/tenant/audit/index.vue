<script lang="ts" setup>
import { onMounted, reactive, ref } from "vue";

import { Page } from "@vben/common-ui";

import { Button, Card, DatePicker, Form, Input, Space, Table, Tag } from "ant-design-vue";

import { getPlatformAuditListApi, type PlatformAuditApi } from "#/api/platform/audit";

defineOptions({ name: "PlatformAudit" });

const loading = ref(false);
const items = ref<PlatformAuditApi.Item[]>([]);
const total = ref(0);
const detailOpen = ref(false);
const detailRecord = ref<PlatformAuditApi.Item>();
const filters = reactive({
  action: "",
  module: "",
  targetId: "",
  traceId: "",
});
const pagination = reactive({
  current: 1,
  pageSize: 10,
});
const range = ref<[string, string]>();

const columns = [
  { dataIndex: "module", title: "模块", width: 120 },
  { dataIndex: "action", title: "动作", width: 120 },
  { dataIndex: "targetId", title: "对象", width: 160 },
  { dataIndex: "actorName", title: "操作人", width: 140 },
  { dataIndex: "traceId", title: "TraceId", width: 180 },
  { dataIndex: "createdAt", title: "时间", width: 180 },
  { fixed: "right" as const, key: "action", title: "操作", width: 90 },
];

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
  filters.action = "";
  filters.module = "";
  filters.targetId = "";
  filters.traceId = "";
  range.value = undefined;
  handleSearch();
}

function formatJson(value: string) {
  try {
    return JSON.stringify(JSON.parse(value || "{}"), null, 2);
  } catch {
    return value || "{}";
  }
}

function handleDetail(record: Record<string, any>) {
  detailRecord.value = record as PlatformAuditApi.Item;
  detailOpen.value = true;
}

onMounted(loadList);
</script>

<template>
  <Page auto-content-height title="平台审计">
    <Card :bordered="false" class="mb-4" size="small">
      <Form layout="inline">
        <Form.Item label="模块">
          <Input v-model:value="filters.module" allow-clear placeholder="tenant" />
        </Form.Item>
        <Form.Item label="动作">
          <Input v-model:value="filters.action" allow-clear placeholder="edit" />
        </Form.Item>
        <Form.Item label="对象">
          <Input v-model:value="filters.targetId" allow-clear placeholder="租户/套餐ID" />
        </Form.Item>
        <Form.Item label="TraceId">
          <Input v-model:value="filters.traceId" allow-clear placeholder="traceId" />
        </Form.Item>
        <Form.Item label="时间">
          <DatePicker.RangePicker v-model:value="range" value-format="YYYY-MM-DD HH:mm:ss" />
        </Form.Item>
        <Form.Item>
          <Space>
            <Button type="primary" @click="handleSearch">查询</Button>
            <Button @click="handleReset">重置</Button>
          </Space>
        </Form.Item>
      </Form>
    </Card>

    <Card :bordered="false" size="small">
      <Table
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
            <span class="font-mono text-xs">{{ record.traceId || "-" }}</span>
          </template>
          <template v-if="column.key === 'action'">
            <Button size="small" type="link" @click="handleDetail(record)">详情</Button>
          </template>
        </template>
      </Table>
    </Card>

    <a-modal v-model:open="detailOpen" :footer="null" title="审计详情" width="760px">
      <a-descriptions :column="2" bordered size="small">
        <a-descriptions-item label="模块">{{ detailRecord?.module }}</a-descriptions-item>
        <a-descriptions-item label="动作">{{ detailRecord?.action }}</a-descriptions-item>
        <a-descriptions-item label="对象">{{ detailRecord?.targetId }}</a-descriptions-item>
        <a-descriptions-item label="操作人">{{ detailRecord?.actorName }}</a-descriptions-item>
        <a-descriptions-item label="TraceId" :span="2">
          {{ detailRecord?.traceId || "-" }}
        </a-descriptions-item>
      </a-descriptions>
      <div class="mt-4 grid grid-cols-2 gap-4">
        <div>
          <div class="mb-2 font-medium">变更前</div>
          <pre class="max-h-80 overflow-auto rounded bg-gray-50 p-3 text-xs">{{
            formatJson(detailRecord?.beforeData || "{}")
          }}</pre>
        </div>
        <div>
          <div class="mb-2 font-medium">变更后</div>
          <pre class="max-h-80 overflow-auto rounded bg-gray-50 p-3 text-xs">{{
            formatJson(detailRecord?.afterData || "{}")
          }}</pre>
        </div>
      </div>
    </a-modal>
  </Page>
</template>

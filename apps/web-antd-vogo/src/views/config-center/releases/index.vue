<script lang="ts" setup>
import { onMounted, reactive, ref, watch } from 'vue';

import { IconifyIcon } from '@vben/icons';

import { message, Modal } from 'ant-design-vue';

import {
  type ConfigCenterApi,
  getConfigAppsApi,
  getConfigEnvironmentsApi,
  getConfigReleaseDetailApi,
  getConfigReleasesApi,
  reviewConfigReleaseApi,
  rollbackConfigReleaseApi,
  stopGrayReleaseApi,
} from '#/api/config-center';

defineOptions({ name: 'ConfigCenterRelease' });

const loading = ref(false);
const saving = ref(false);
const apps = ref<ConfigCenterApi.App[]>([]);
const environments = ref<ConfigCenterApi.Environment[]>([]);
const releases = ref<ConfigCenterApi.Release[]>([]);
const total = ref(0);
const detailOpen = ref(false);
const reviewOpen = ref(false);
const detail = ref<{ diff: ConfigCenterApi.ReleaseDiff[]; release: ConfigCenterApi.Release }>();
const currentRelease = ref<ConfigCenterApi.Release>();
const reviewForm = reactive({ approve: true, comment: '' });
const filters = reactive({
  appId: undefined as string | undefined,
  environmentId: undefined as string | undefined,
  page: 1,
  pageSize: 20,
  releaseType: undefined as string | undefined,
  status: undefined as string | undefined,
});

const columns = [
  { dataIndex: 'appName', title: '应用', width: 150 },
  { dataIndex: 'environment', title: '环境', width: 85 },
  { dataIndex: 'cluster', title: '集群', width: 110 },
  { dataIndex: 'namespace', title: '命名空间', width: 150 },
  { dataIndex: 'version', title: '版本', width: 78 },
  { dataIndex: 'title', ellipsis: true, title: '发布标题' },
  { dataIndex: 'releaseType', title: '类型', width: 95 },
  { dataIndex: 'status', title: '状态', width: 95 },
  { dataIndex: 'requestedName', title: '申请人', width: 105 },
  { dataIndex: 'requestedAt', title: '申请时间', width: 175 },
  { fixed: 'right' as const, key: 'action', title: '操作', width: 230 },
];

const diffColumns = [
  { dataIndex: 'key', title: '配置键', width: 220 },
  { dataIndex: 'change', title: '变更', width: 80 },
  { dataIndex: 'oldValue', title: '原值' },
  { dataIndex: 'newValue', title: '新值' },
];

const statusMeta: Record<string, { color: string; label: string }> = {
  pending: { color: 'orange', label: '待审批' },
  published: { color: 'green', label: '已发布' },
  rejected: { color: 'red', label: '已驳回' },
  stopped: { color: 'default', label: '已停止' },
};

const typeMeta: Record<string, { color: string; label: string }> = {
  gray: { color: 'purple', label: '灰度' },
  normal: { color: 'blue', label: '全量' },
  rollback: { color: 'cyan', label: '回滚' },
};

async function loadApps() {
  apps.value = (await getConfigAppsApi({ page: 1, pageSize: 200 })).items;
}

async function loadEnvironments() {
  environments.value = filters.appId ? (await getConfigEnvironmentsApi(filters.appId)).items : [];
  if (!environments.value.some((item) => item.id === filters.environmentId))
    filters.environmentId = undefined;
}

async function loadData() {
  loading.value = true;
  try {
    const data = await getConfigReleasesApi(filters);
    releases.value = data.items;
    total.value = data.total;
  } finally {
    loading.value = false;
  }
}

watch(
  () => filters.appId,
  async () => {
    await loadEnvironments();
    filters.page = 1;
    await loadData();
  },
);

async function showDetail(record: ConfigCenterApi.Release) {
  detail.value = await getConfigReleaseDetailApi(record.id);
  detailOpen.value = true;
}

function openReview(record: ConfigCenterApi.Release, approve: boolean) {
  currentRelease.value = record;
  reviewForm.approve = approve;
  reviewForm.comment = '';
  reviewOpen.value = true;
}

async function submitReview() {
  if (!currentRelease.value) return;
  saving.value = true;
  try {
    await reviewConfigReleaseApi({
      approve: reviewForm.approve,
      comment: reviewForm.comment,
      releaseId: currentRelease.value.id,
    });
    message.success(reviewForm.approve ? '已通过发布申请' : '已驳回发布申请');
    reviewOpen.value = false;
    await loadData();
  } finally {
    saving.value = false;
  }
}

function rollback(record: ConfigCenterApi.Release) {
  Modal.confirm({
    content: `将创建一个新版本，并恢复到 v${record.version} 的配置内容。生产环境仍遵循审批规则。`,
    okText: '确认回滚',
    title: '回滚配置版本',
    async onOk() {
      const result = await rollbackConfigReleaseApi({ releaseId: record.id });
      message.success(result.status === 'pending' ? '回滚申请已提交审批' : '回滚成功');
      await loadData();
    },
  });
}

function stopGray(record: ConfigCenterApi.Release) {
  Modal.confirm({
    content: '停止后，命中灰度规则的客户端会恢复读取当前全量版本。',
    okText: '停止灰度',
    title: '停止灰度发布',
    async onOk() {
      await stopGrayReleaseApi(record.id);
      message.success('灰度发布已停止');
      await loadData();
    },
  });
}

function resetFilters() {
  Object.assign(filters, {
    appId: undefined,
    environmentId: undefined,
    page: 1,
    releaseType: undefined,
    status: undefined,
  });
  loadData();
}

function tableChange(pagination: { current: number; pageSize: number }) {
  filters.page = pagination.current;
  filters.pageSize = pagination.pageSize;
  loadData();
}

function diffChangeLabel(change: ConfigCenterApi.ReleaseDiff['change']) {
  return { added: '新增', modified: '修改', removed: '删除' }[change];
}

onMounted(async () => {
  await loadApps();
  await loadData();
});
</script>

<template>
  <div class="release-page p-4">
    <div class="page-band">
      <div class="filters">
        <a-select
          v-model:value="filters.appId"
          allow-clear
          class="filter-control wide"
          placeholder="全部应用"
          :options="apps.map((item) => ({ label: `${item.name} · ${item.appId}`, value: item.id }))"
        />
        <a-select
          v-model:value="filters.environmentId"
          allow-clear
          class="filter-control"
          placeholder="全部环境"
          :options="environments.map((item) => ({ label: item.code, value: item.id }))"
          @change="
            () => {
              filters.page = 1;
              loadData();
            }
          "
        />
        <a-select
          v-model:value="filters.status"
          allow-clear
          class="filter-control"
          placeholder="全部状态"
          :options="
            Object.entries(statusMeta).map(([value, item]) => ({ label: item.label, value }))
          "
          @change="
            () => {
              filters.page = 1;
              loadData();
            }
          "
        />
        <a-select
          v-model:value="filters.releaseType"
          allow-clear
          class="filter-control"
          placeholder="全部类型"
          :options="Object.entries(typeMeta).map(([value, item]) => ({ label: item.label, value }))"
          @change="
            () => {
              filters.page = 1;
              loadData();
            }
          "
        />
        <a-button title="重置筛选" @click="resetFilters">
          <template #icon><IconifyIcon icon="lucide:rotate-ccw" /></template>
        </a-button>
      </div>
      <a-button :loading="loading" title="刷新" @click="loadData">
        <template #icon><IconifyIcon icon="lucide:refresh-cw" /></template>
      </a-button>
    </div>

    <div class="release-table">
      <div class="table-heading">
        <div><strong>发布记录</strong><span>不可变版本、审批与灰度状态</span></div>
        <a-badge
          :count="releases.filter((item) => item.status === 'pending').length"
          :number-style="{ backgroundColor: '#fa8c16' }"
        >
          <span class="pending-label">待审批</span>
        </a-badge>
      </div>
      <a-table
        :columns="columns"
        :data-source="releases"
        :loading="loading"
        :pagination="{
          current: filters.page,
          pageSize: filters.pageSize,
          showSizeChanger: true,
          showTotal: (value: number) => `共 ${value} 条`,
          total,
        }"
        row-key="id"
        size="small"
        :scroll="{ x: 1400 }"
        @change="tableChange"
      >
        <template #bodyCell="{ column, record }">
          <template v-if="column.dataIndex === 'appName'">
            <div class="cell-main">{{ record.appName }}</div>
            <div class="cell-sub">{{ record.appId }}</div>
          </template>
          <template v-else-if="column.dataIndex === 'version'">
            <span class="font-mono">v{{ record.version }}</span>
          </template>
          <template v-else-if="column.dataIndex === 'releaseType'">
            <a-tag :color="typeMeta[record.releaseType]?.color">
              {{ typeMeta[record.releaseType]?.label }}
            </a-tag>
          </template>
          <template v-else-if="column.dataIndex === 'status'">
            <a-tag :color="statusMeta[record.status]?.color">
              {{ statusMeta[record.status]?.label }}
            </a-tag>
          </template>
          <template v-else-if="column.key === 'action'">
            <a-button size="small" type="link" @click="showDetail(record)">差异</a-button>
            <template v-if="record.status === 'pending'">
              <a-button size="small" type="link" @click="openReview(record, true)">通过</a-button><a-button danger size="small" type="link" @click="openReview(record, false)">
                驳回
              </a-button>
            </template>
            <a-button
              v-else-if="record.releaseType === 'gray' && record.status === 'published'"
              danger
              size="small"
              type="link"
              @click="stopGray(record)"
            >
              停止灰度
            </a-button>
            <a-button
              v-else-if="
                record.releaseType !== 'gray' && ['published', 'stopped'].includes(record.status)
              "
              size="small"
              type="link"
              @click="rollback(record)"
            >
              回滚至此
            </a-button>
          </template>
        </template>
      </a-table>
    </div>

    <a-drawer v-model:open="detailOpen" title="发布详情" width="min(880px, 92vw)">
      <template v-if="detail">
        <a-descriptions bordered :column="2" size="small">
          <a-descriptions-item label="应用">
            {{ detail.release.appName }} · {{ detail.release.appId }}
          </a-descriptions-item>
          <a-descriptions-item label="范围">
            {{ detail.release.environment }}/{{ detail.release.cluster }}/{{
              detail.release.namespace
            }}
          </a-descriptions-item>
          <a-descriptions-item label="版本">v{{ detail.release.version }}</a-descriptions-item>
          <a-descriptions-item label="Release Key">
            <span class="font-mono break-all">{{ detail.release.releaseKey }}</span>
          </a-descriptions-item>
          <a-descriptions-item label="申请人">
            {{ detail.release.requestedName || '-' }}
          </a-descriptions-item>
          <a-descriptions-item label="审批人">
            {{ detail.release.reviewedName || '-' }}
          </a-descriptions-item>
          <a-descriptions-item label="发布说明" :span="2">
            {{ detail.release.comment || '-' }}
          </a-descriptions-item>
          <a-descriptions-item v-if="detail.release.reviewComment" label="审批意见" :span="2">
            {{ detail.release.reviewComment }}
          </a-descriptions-item>
        </a-descriptions>
        <div v-if="detail.release.releaseType === 'gray'" class="gray-rule">
          <strong>灰度规则</strong>
          <div>IP：{{ detail.release.grayRule.ips.join(', ') || '-' }}</div>
          <div>
            标签：{{
              Object.entries(detail.release.grayRule.labels)
                .map(([key, value]) => `${key}=${value.join('|')}`)
                .join(', ') || '-'
            }}
          </div>
        </div>
        <div class="diff-heading">
          配置差异 <span>{{ detail.diff.length }} 项</span>
        </div>
        <a-table
          :columns="diffColumns"
          :data-source="detail.diff"
          :pagination="false"
          row-key="key"
          size="small"
        >
          <template #bodyCell="{ column, record }">
            <template v-if="column.dataIndex === 'key'">
              <span class="font-mono">{{ record.key }}</span><IconifyIcon
                v-if="record.isSecret"
                class="ml-2 text-orange-500"
                icon="lucide:lock-keyhole"
              />
            </template>
            <template v-else-if="column.dataIndex === 'change'">
              <a-tag
                :color="
                  record.change === 'added'
                    ? 'green'
                    : record.change === 'removed'
                      ? 'red'
                      : 'orange'
                "
              >
                {{ diffChangeLabel(record.change) }}
              </a-tag>
            </template>
            <template v-else-if="['oldValue', 'newValue'].includes(column.dataIndex)">
              <pre class="diff-value">{{ record[column.dataIndex] || '-' }}</pre>
            </template>
          </template>
        </a-table>
      </template>
    </a-drawer>

    <a-modal
      v-model:open="reviewOpen"
      :confirm-loading="saving"
      :ok-button-props="{ danger: !reviewForm.approve }"
      :ok-text="reviewForm.approve ? '通过并发布' : '确认驳回'"
      :title="reviewForm.approve ? '通过发布申请' : '驳回发布申请'"
      @ok="submitReview"
    >
      <a-alert
        class="mb-4"
        :message="
          reviewForm.approve ? '通过后配置立即对客户端生效。' : '驳回后申请结束，草稿仍保留。'
        "
        show-icon
        :type="reviewForm.approve ? 'warning' : 'error'"
      />
      <a-form layout="vertical">
        <a-form-item label="审批意见">
          <a-textarea v-model:value="reviewForm.comment" :rows="4" />
        </a-form-item>
      </a-form>
    </a-modal>
  </div>
</template>

<style scoped>
.page-band {
  display: flex;
  align-items: center;
  justify-content: space-between;
  min-height: 58px;
  padding: 10px 12px;
  background: hsl(var(--card));
  border: 1px solid hsl(var(--border));
  border-radius: 6px 6px 0 0;
}

.filters {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}

.filter-control {
  width: 140px;
}

.filter-control.wide {
  width: 230px;
}

.release-table {
  min-height: calc(100vh - 170px);
  background: hsl(var(--card));
  border: 1px solid hsl(var(--border));
  border-top: 0;
}

.table-heading {
  display: flex;
  align-items: center;
  justify-content: space-between;
  min-height: 56px;
  padding: 10px 14px;
  border-bottom: 1px solid hsl(var(--border));
}

.table-heading strong {
  display: block;
  font-size: 16px;
}

.table-heading span,
.cell-sub {
  font-size: 12px;
  color: hsl(var(--muted-foreground));
}

.pending-label {
  display: inline-block;
  padding-right: 8px;
  color: hsl(var(--foreground)) !important;
}

.cell-main {
  font-weight: 500;
}

.gray-rule {
  display: grid;
  gap: 5px;
  padding: 12px;
  margin-top: 16px;
  background: hsl(var(--muted));
  border-radius: 4px;
}

.diff-heading {
  margin: 20px 0 10px;
  font-weight: 600;
}

.diff-heading span {
  font-size: 12px;
  font-weight: 400;
  color: hsl(var(--muted-foreground));
}

.diff-value {
  max-height: 180px;
  margin: 0;
  overflow: auto;
  font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
  overflow-wrap: anywhere;
  white-space: pre-wrap;
}

@media (max-width: 720px) {
  .page-band {
    align-items: flex-end;
  }

  .filter-control,
  .filter-control.wide {
    flex: 1 1 150px;
    width: auto;
  }
}
</style>

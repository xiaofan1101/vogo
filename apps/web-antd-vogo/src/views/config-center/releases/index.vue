<script lang="ts" setup>
import type { ConfigCenterApi } from '#/api/config-center';

import { computed, onMounted, reactive, ref, watch } from 'vue';

import { IconifyIcon } from '@vben/icons';

import { message, Modal } from 'ant-design-vue';

import {
  getConfigAppsApi,
  getConfigEnvironmentsApi,
  getConfigReleaseDetailApi,
  getConfigReleasesApi,
  reviewConfigReleaseApi,
  rollbackConfigReleaseApi,
  stopGrayReleaseApi,
} from '#/api/config-center';
import BusinessDataView from '#/components/business-data-view.vue';
import ListSearchActions from '#/components/list-search-actions.vue';
import TableRowActions from '#/components/table-row-actions.vue';
import { useListExport } from '#/composables/use-list-export';
import { useListQuery } from '#/composables/use-list-query';
import { useRemoteOptions } from '#/composables/use-remote-options';
import { useTableExportSelection } from '#/composables/use-table-batch-selection';
import { $t } from '#/locales';
import { createActionColumn } from '#/utils/action-column';
import { renderDateTimeCell } from '#/utils/date-time-cell';
import { LIST_WIDTH } from '#/utils/list-column-width';
import { labelValue } from '#/utils/list-text';

defineOptions({ name: 'ConfigCenterRelease' });
const { listExport, setListExport } = useListExport();
const loading = ref(false);
const saving = ref(false);
const environments = ref<ConfigCenterApi.Environment[]>([]);
const releases = ref<ConfigCenterApi.Release[]>([]);
const exportSelection = useTableExportSelection(() => releases.value.map((row) => row.id));
const total = ref(0);
const retainedPerNamespace = ref<number>();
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

const columns = computed(() => [
  {
    fixed: 'left' as const,
    dataIndex: 'appName',
    title: $t('config-center.common.application'),
    width: 180,
  },
  { dataIndex: 'appId', title: $t('config-center.config.applicationCode'), width: 210 },
  {
    dataIndex: 'environment',
    title: $t('config-center.common.environment'),
    width: LIST_WIDTH.environment,
  },
  { dataIndex: 'cluster', title: $t('config-center.common.cluster'), width: 140 },
  { dataIndex: 'namespace', title: $t('config-center.common.namespace'), width: 150 },
  { dataIndex: 'version', title: $t('config-center.releases.version'), width: 78 },
  {
    dataIndex: 'title',
    ellipsis: true,
    title: $t('config-center.releases.releaseTitle'),
    width: 260,
  },
  { dataIndex: 'releaseType', title: $t('config-center.common.type'), width: 95 },
  {
    dataIndex: 'requestedName',
    title: $t('config-center.releases.requester'),
    width: LIST_WIDTH.actor,
  },
  {
    customRender: renderDateTimeCell,
    dataIndex: 'requestedAt',
    title: $t('config-center.releases.requestedAt'),
    width: LIST_WIDTH.dateTime,
  },
  { dataIndex: 'status', title: $t('config-center.common.status'), width: LIST_WIDTH.status },
  createActionColumn(3, 220),
]);

const diffColumns = computed(() => [
  { dataIndex: 'key', title: $t('config-center.config.configKey'), width: 220 },
  { dataIndex: 'change', title: $t('config-center.common.change'), width: 80 },
  { dataIndex: 'oldValue', title: $t('config-center.releases.oldValue'), width: 320 },
  { dataIndex: 'newValue', title: $t('config-center.releases.newValue'), width: 320 },
]);

const statusMeta = computed<Record<string, { color: string; label: string }>>(() => ({
  pending: { color: 'orange', label: $t('config-center.releases.status.pending') },
  published: { color: 'green', label: $t('config-center.releases.status.published') },
  rejected: { color: 'red', label: $t('config-center.releases.status.rejected') },
  stopped: { color: 'default', label: $t('config-center.releases.status.stopped') },
}));

const typeMeta = computed<Record<string, { color: string; label: string }>>(() => ({
  gray: { color: 'purple', label: $t('config-center.releases.type.gray') },
  normal: { color: 'blue', label: $t('config-center.releases.type.normal') },
  rollback: { color: 'cyan', label: $t('config-center.releases.type.rollback') },
}));

// 应用下拉先列前 200 个，输入关键字再到后端搜：应用多于 200 个时后面的也能选到。
const appSearch = useRemoteOptions(async (keyword) => {
  const result = await getConfigAppsApi({ keyword: keyword || undefined, page: 1, pageSize: 200 });
  return result.items.map((item) => ({ label: `${item.name} · ${item.appId}`, value: item.id }));
});
const appOptions = computed(() => appSearch.optionsWith(filters.appId ? [filters.appId] : []));

async function loadApps() {
  await appSearch.search();
}

async function loadEnvironments() {
  if (filters.appId) {
    const result = await getConfigEnvironmentsApi(filters.appId);
    environments.value = result.items;
  } else {
    environments.value = [];
  }
  if (!environments.value.some((item) => item.id === filters.environmentId))
    filters.environmentId = undefined;
}

async function loadData() {
  const isCurrent = beginRequest();
  loading.value = true;
  try {
    const listParams = {
      ...applied.value,
      page: filters.page,
      pageSize: filters.pageSize,
    };
    const data = await getConfigReleasesApi(listParams);
    if (!isCurrent()) return;
    setListExport('release', listParams, data);

    releases.value = data.items;
    total.value = data.total;
    retainedPerNamespace.value = data.retainedPerNamespace;
  } finally {
    if (isCurrent()) loading.value = false;
  }
}

watch(
  () => filters.appId,
  async () => {
    exportSelection.clearSelection();
    await loadEnvironments();
    await search();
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
    message.success(
      reviewForm.approve
        ? $t('config-center.releases.reviewApproved')
        : $t('config-center.releases.reviewRejected'),
    );
    reviewOpen.value = false;
    await refresh();
  } finally {
    saving.value = false;
  }
}

function rollback(record: ConfigCenterApi.Release) {
  Modal.confirm({
    content: $t('config-center.releases.rollbackConfirm', { version: record.version }),
    okText: $t('config-center.releases.confirmRollback'),
    title: $t('config-center.releases.rollbackVersion'),
    async onOk() {
      const result = await rollbackConfigReleaseApi({ releaseId: record.id });
      message.success(
        result.status === 'pending'
          ? $t('config-center.releases.rollbackPending')
          : $t('config-center.releases.rollbackSuccess'),
      );
      await refresh();
    },
  });
}

function stopGray(record: ConfigCenterApi.Release) {
  Modal.confirm({
    content: $t('config-center.releases.stopGrayConfirm'),
    okText: $t('config-center.releases.stopGray'),
    title: $t('config-center.releases.stopGrayRelease'),
    async onOk() {
      await stopGrayReleaseApi(record.id);
      message.success($t('config-center.releases.grayStopped'));
      await refresh();
    },
  });
}

const { applied, beginRequest, refresh, apply } = useListQuery({
  clearSelection: exportSelection.clearSelection,
  filters: () => ({
    appId: filters.appId,
    environmentId: filters.environmentId,
    releaseType: filters.releaseType,
    status: filters.status,
  }),
  load: loadData,
});

function search() {
  apply();
  filters.page = 1;
  return loadData();
}

function resetFilters() {
  const hadApp = Boolean(filters.appId);
  Object.assign(filters, {
    appId: undefined,
    environmentId: undefined,
    page: 1,
    releaseType: undefined,
    status: undefined,
  });
  if (!hadApp) search();
}

function tableChange(pagination: { current: number; pageSize: number }) {
  filters.page = pagination.current;
  filters.pageSize = pagination.pageSize;
  loadData();
}

function diffChangeLabel(change: ConfigCenterApi.ReleaseDiff['change']) {
  return {
    added: $t('config-center.releases.change.added'),
    modified: $t('config-center.releases.change.modified'),
    removed: $t('config-center.releases.change.removed'),
  }[change];
}

onMounted(async () => {
  // 等选项时表格就显示加载中，免得先闪出空表和「共 0 条」。
  loading.value = true;
  try {
    await loadApps();
  } finally {
    loading.value = false;
  }
  await loadData();
});
</script>

<template>
  <BusinessDataView
    :export-selection="exportSelection"
    :list-export="listExport"
    :description="
      retainedPerNamespace
        ? $t('config-center.releases.recordsDescription', { count: retainedPerNamespace })
        : undefined
    "
    :title="$t('navigation.ConfigCenterRelease')"
  >
    <template #extra>
      <a-badge
        :count="releases.filter((item) => item.status === 'pending').length"
        :number-style="{ backgroundColor: '#fa8c16' }"
      >
        <span class="pending-label">{{ $t('config-center.releases.status.pending') }}</span>
      </a-badge>
    </template>
    <template #search>
      <a-form layout="inline" @submit.prevent="search">
        <a-form-item :label="$t('config-center.common.application')">
          <a-select
            v-model:value="filters.appId"
            allow-clear
            :placeholder="$t('config-center.common.allApplications')"
            style="width: 230px"
            :filter-option="false"
            :loading="appSearch.loading.value"
            :options="appOptions"
            show-search
            @search="appSearch.search"
          />
        </a-form-item>
        <a-form-item :label="$t('config-center.common.environment')">
          <a-select
            v-model:value="filters.environmentId"
            allow-clear
            :placeholder="$t('config-center.common.allEnvironments')"
            style="width: 140px"
            :options="environments.map((item) => ({ label: item.code, value: item.id }))"
            @change="search"
          />
        </a-form-item>
        <a-form-item :label="$t('config-center.common.status')">
          <a-select
            v-model:value="filters.status"
            allow-clear
            :placeholder="$t('config-center.common.allStatuses')"
            style="width: 140px"
            :options="
              Object.entries(statusMeta).map(([value, item]) => ({ label: item.label, value }))
            "
            @change="search"
          />
        </a-form-item>
        <a-form-item :label="$t('config-center.common.type')">
          <a-select
            v-model:value="filters.releaseType"
            allow-clear
            :placeholder="$t('config-center.common.allTypes')"
            style="width: 140px"
            :options="
              Object.entries(typeMeta).map(([value, item]) => ({ label: item.label, value }))
            "
            @change="search"
          />
        </a-form-item>
        <a-form-item>
          <ListSearchActions :loading="loading" @reset="resetFilters" @refresh="refresh" />
        </a-form-item>
      </a-form>
    </template>
    <a-table
      :row-selection="exportSelection.rowSelection"
      :columns="columns"
      :data-source="releases"
      :loading="loading"
      :pagination="{
        current: filters.page,
        pageSize: filters.pageSize,
        showSizeChanger: true,
        total,
      }"
      row-key="id"
      size="small"
      :scroll="{ x: 1400 }"
      @change="tableChange"
    >
      <template #bodyCell="{ column, record }">
        <template v-if="column.dataIndex === 'version'">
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
        <TableRowActions
          v-else-if="column.key === 'action'"
          :items="[
            {
              key: 'detail',
              label: $t('config-center.releases.diff'),
              run: () => showDetail(record),
            },
            {
              key: 'approve',
              access: 'config-center:release:review',
              label: $t('config-center.releases.approve'),
              visible: Boolean(record.status === 'pending'),
              run: () => openReview(record, true),
            },
            {
              key: 'reject',
              access: 'config-center:release:review',
              label: $t('config-center.releases.reject'),
              visible: Boolean(record.status === 'pending'),
              danger: true,
              run: () => openReview(record, false),
            },
            {
              key: 'stopGray',
              access: 'config-center:release:gray',
              label: $t('config-center.releases.stopGray'),
              visible: Boolean(record.releaseType === 'gray' && record.status === 'published'),
              danger: true,
              run: () => stopGray(record),
            },
            {
              key: 'rollback',
              access: 'config-center:release:rollback',
              label: $t('config-center.releases.rollbackHere'),
              visible: Boolean(
                record.releaseType !== 'gray' && ['published', 'stopped'].includes(record.status),
              ),
              run: () => rollback(record),
            },
          ]"
        />
      </template>
    </a-table>

    <a-drawer
      v-model:open="detailOpen"
      :title="$t('config-center.releases.details')"
      width="min(880px, 92vw)"
    >
      <template v-if="detail">
        <a-descriptions bordered :column="2" size="small">
          <a-descriptions-item :label="$t('config-center.common.application')">
            {{ detail.release.appName }} · {{ detail.release.appId }}
          </a-descriptions-item>
          <a-descriptions-item :label="$t('config-center.releases.scope')">
            {{ detail.release.environment }}/{{ detail.release.cluster }}/{{
              detail.release.namespace
            }}
          </a-descriptions-item>
          <a-descriptions-item :label="$t('config-center.releases.version')">
            v{{ detail.release.version }}
          </a-descriptions-item>
          <a-descriptions-item label="Release Key">
            <span class="font-mono break-all">{{ detail.release.releaseKey }}</span>
          </a-descriptions-item>
          <a-descriptions-item :label="$t('config-center.releases.requester')">
            {{ detail.release.requestedName || '-' }}
          </a-descriptions-item>
          <a-descriptions-item :label="$t('config-center.releases.reviewer')">
            {{ detail.release.reviewedName || '-' }}
          </a-descriptions-item>
          <a-descriptions-item :label="$t('config-center.releases.releaseNotes')" :span="2">
            {{ detail.release.comment || '-' }}
          </a-descriptions-item>
          <a-descriptions-item
            v-if="detail.release.reviewComment"
            :label="$t('config-center.releases.reviewComment')"
            :span="2"
          >
            {{ detail.release.reviewComment }}
          </a-descriptions-item>
        </a-descriptions>
        <div v-if="detail.release.releaseType === 'gray'" class="gray-rule">
          <strong>{{ $t('config-center.releases.grayRule') }}</strong>
          <div>{{ labelValue('IP', detail.release.grayRule.ips.join(', ') || '-') }}</div>
          <div>
            {{
              labelValue(
                $t('config-center.common.labels'),
                Object.entries(detail.release.grayRule.labels)
                  .map(([key, value]) => `${key}=${value.join('|')}`)
                  .join(', ') || '-',
              )
            }}
          </div>
        </div>
        <div class="diff-heading">
          {{ $t('config-center.releases.configDiff') }}
          <span>{{ $t('config-center.common.itemTotal', { total: detail.diff.length }) }}</span>
        </div>
        <a-table
          :scroll="{ x: 'max-content' }"
          :columns="diffColumns"
          :data-source="detail.diff"
          :pagination="false"
          row-key="key"
          size="small"
        >
          <template #bodyCell="{ column, record }">
            <template v-if="column.dataIndex === 'key'">
              <div class="flex min-w-0 items-center gap-2">
                <span class="min-w-0 truncate font-mono" :title="record.key">{{ record.key }}</span>
                <IconifyIcon
                  v-if="record.isSecret"
                  class="shrink-0 text-orange-500"
                  icon="lucide:lock-keyhole"
                />
              </div>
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
      centered
      v-model:open="reviewOpen"
      :confirm-loading="saving"
      :ok-button-props="{ danger: !reviewForm.approve }"
      :ok-text="
        reviewForm.approve
          ? $t('config-center.releases.approveAndPublish')
          : $t('config-center.releases.confirmReject')
      "
      :title="
        reviewForm.approve
          ? $t('config-center.releases.approveRequest')
          : $t('config-center.releases.rejectRequest')
      "
      @ok="submitReview"
    >
      <a-alert
        class="mb-4"
        :message="
          reviewForm.approve
            ? $t('config-center.releases.approveEffect')
            : $t('config-center.releases.rejectEffect')
        "
        show-icon
        :type="reviewForm.approve ? 'warning' : 'error'"
      />
      <a-form layout="vertical">
        <a-form-item :label="$t('config-center.releases.reviewComment')">
          <a-textarea v-model:value="reviewForm.comment" :maxlength="1000" :rows="4" show-count />
        </a-form-item>
      </a-form>
    </a-modal>
  </BusinessDataView>
</template>

<style scoped>
.pending-label {
  display: inline-block;
  padding-inline-end: 8px;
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
</style>

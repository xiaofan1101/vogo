<script setup lang="ts">
import type { TablePaginationConfig } from 'ant-design-vue';

import type { DeptApi } from '#/api/system/dept';
import type { Employee } from '#/api/system/employee';

import { computed, reactive, ref, watch } from 'vue';
import { RouterLink } from 'vue-router';

import { useAccess } from '@vben/access';

import { message } from 'ant-design-vue';

import { getDeptListApi } from '#/api/system/dept';
import {
  associateEmployeeApi,
  getEmployeesApi,
  setEmployeePrimaryApi,
} from '#/api/system/employee';
import { provideTableExport } from '#/components/resizable-table/table-export';
import TableExportButton from '#/components/resizable-table/table-export-button.vue';
import TableBatchActions from '#/components/table-batch-actions.vue';
import TableRowActions from '#/components/table-row-actions.vue';
import { useListExport } from '#/composables/use-list-export';
import { useListQuery } from '#/composables/use-list-query';
import { useTableExportSelection } from '#/composables/use-table-batch-selection';
import { $t } from '#/locales';
import { createActionColumn } from '#/utils/action-column';
import { LIST_WIDTH } from '#/utils/list-column-width';
defineOptions({ name: 'DepartmentEmployees' });
const props = defineProps<{
  deptId?: string;
  sourceId?: string;
  split?: boolean;
  unassigned?: boolean;
}>();

const { listExport, setListExport } = useListExport();
const tableExport = provideTableExport();
const t = (key: string) => $t(`identity.employees.${key}`);
const { hasAccessByCodes } = useAccess();
const canView = computed(() => hasAccessByCodes(['system:dept:members']));
const canViewAccounts = computed(() => hasAccessByCodes(['system:user:list']));
const busy = ref(false);
const canManage = ref(false);
const keyword = ref('');
const pending = ref(false);
const rows = ref<Employee[]>([]);
const memberTable = ref<{ scrollToTop: () => void }>();
const exportSelection = useTableExportSelection(() => rows.value.map((row) => row.id));
const pagination = reactive({ current: 1, pageSize: 10, total: 0 });
const { applied, beginRequest, apply, refresh } = useListQuery({
  filters: () => ({ keyword: keyword.value, pending: pending.value }),
  pagination,
  load,
  clearSelection: exportSelection.clearSelection,
});
async function load() {
  const isCurrent = beginRequest();
  listExport.value = undefined;
  if (!canView.value) {
    busy.value = false;
    rows.value = [];
    pagination.total = 0;
    canManage.value = false;
    return;
  }
  busy.value = true;
  try {
    const listParams = {
      deptId: props.deptId,
      unassigned: props.unassigned || undefined,
      sourceId: props.sourceId,
      page: pagination.current,
      pageSize: pagination.pageSize,
      keyword: applied.value.keyword,
      pending: applied.value.pending || undefined,
    };
    const data = await getEmployeesApi(listParams);
    if (!isCurrent()) return;
    setListExport('employee', listParams, data, ['deptId', 'unassigned', 'sourceId']);
    rows.value = data.items;
    pagination.total = data.total;
    canManage.value = data.canManage;
  } finally {
    if (isCurrent()) busy.value = false;
  }
}
function search() {
  apply();
  if (props.split) memberTable.value?.scrollToTop();
  void load();
}
function handleTableChange(page: TablePaginationConfig) {
  pagination.current = page.current ?? 1;
  pagination.pageSize = page.pageSize ?? pagination.pageSize;
  void load();
}
watch(() => [props.deptId, props.sourceId, props.unassigned, canView.value], search, {
  immediate: true,
});
const columns = computed(() => [
  {
    key: 'displayName',
    dataIndex: 'displayName',
    ellipsis: true,
    title: t('displayName'),
    width: LIST_WIDTH.personName,
  },
  { key: 'sourceName', dataIndex: 'sourceName', title: t('sourceName'), width: 200 },
  { key: 'primaryDept', dataIndex: 'primaryDept', title: t('primaryDept'), width: 200 },
  {
    key: 'employmentStatus',
    dataIndex: 'employmentStatus',
    title: t('employmentStatus'),
    width: 150,
  },
  { key: 'account', dataIndex: 'account', title: t('account'), width: 240 },
  createActionColumn(2, 205),
]);
const primaryDept = ref('0');
const primaryOpen = ref(false);
const saving = ref(false);
const selected = ref<Employee>();
const localDepartments = ref<DeptApi.Item[]>([]);
const primaryLoading = ref(false);
function primaryDeptName(record: Employee) {
  return (
    record.departments.find((d) => d.deptId === record.primaryDeptId)?.deptName ||
    (record.local ? t('unassigned') : '—')
  );
}

function flattenDepartments(items: DeptApi.Item[]): DeptApi.Item[] {
  return items.flatMap((item) => [item, ...flattenDepartments(item.children || [])]);
}
const primaryOptions = computed(() => {
  if (selected.value?.local)
    return flattenDepartments(localDepartments.value)
      .filter(
        (dept) => dept.status === 1 && (!dept.identitySourceId || dept.identitySourceId === '0'),
      )
      .map((dept) => ({ value: dept.id, label: dept.name }));
  const seen = new Set<string>();
  return (selected.value?.departments || [])
    .filter(
      (d) => d.status === 'active' && d.deptId !== '0' && !seen.has(d.deptId) && seen.add(d.deptId),
    )
    .map((d) => ({ value: d.deptId, label: d.deptName }));
});
async function editPrimary(item: Employee) {
  selected.value = item;
  primaryDept.value = item.primaryDeptId;
  primaryOpen.value = true;
  localDepartments.value = [];
  if (item.local) {
    primaryLoading.value = true;
    try {
      localDepartments.value = await getDeptListApi();
    } finally {
      primaryLoading.value = false;
    }
  }
}
async function savePrimary() {
  if (!selected.value) return;
  saving.value = true;
  try {
    await setEmployeePrimaryApi({
      id: selected.value.id,
      version: selected.value.version,
      deptId: primaryDept.value,
    });
    primaryOpen.value = false;
    message.success(t('saved'));
    await refresh();
  } finally {
    saving.value = false;
  }
}
const associateOpen = ref(false);
const target = ref<string>();
const candidates = ref<Employee[]>([]);
const targetBusy = ref(false);
let targetRequest = 0;
async function findCandidates(value = '') {
  const seq = ++targetRequest;
  targetBusy.value = true;
  try {
    const data = await getEmployeesApi({ keyword: value, page: 1, pageSize: 50 });
    if (seq === targetRequest)
      candidates.value = data.items.filter((e) => !e.local && e.id !== selected.value?.id);
  } finally {
    if (seq === targetRequest) targetBusy.value = false;
  }
}
function associate(item: Employee) {
  selected.value = item;
  target.value = undefined;
  associateOpen.value = true;
  void findCandidates();
}
async function saveAssociation() {
  const to = candidates.value.find((e) => e.id === target.value);
  if (!selected.value || !to) return;
  saving.value = true;
  try {
    await associateEmployeeApi({
      fromId: selected.value.id,
      toId: to.id,
      fromVersion: selected.value.version,
      toVersion: to.version,
    });
    associateOpen.value = false;
    message.success(t('saved'));
    await refresh();
  } finally {
    saving.value = false;
  }
}
</script>
<template>
  <template v-if="canView">
    <div class="flex flex-wrap items-center gap-3" :class="split ? 'mb-2' : 'mb-4'">
      <h4 v-if="split" class="m-0 shrink-0 font-medium">{{ t('title') }}</h4>
      <a-input-search
        v-model:value="keyword"
        :placeholder="t('search')"
        style="width: 260px"
        allow-clear
        @search="search"
      />
      <a-checkbox v-model:checked="pending" @change="search">
        {{ t('pendingOnly') }}
      </a-checkbox>
      <a-button @click="refresh">
        {{ $t('identity.refresh') }}
      </a-button>
      <TableBatchActions
        :selected-count="exportSelection.selectedCount"
        @clear="exportSelection.clearSelection"
      />
      <TableExportButton v-if="listExport" :list-export="listExport" :registry="tableExport" />
    </div>
    <a-table
      ref="memberTable"
      :size="split ? 'small' : undefined"
      :row-selection="exportSelection.rowSelection"
      :data-source="rows"
      :columns="columns"
      row-key="id"
      :loading="busy"
      :scroll="{ x: 1000 }"
      :pagination="pagination"
      @change="handleTableChange"
    >
      <template #bodyCell="{ column, record }">
        <template v-if="column.key === 'sourceName'">
          <a-tag v-if="record.local">{{ t('localSource') }}</a-tag>
          <span v-else>{{ record.sourceName }}</span>
        </template>
        <template v-else-if="column.key === 'displayName'">
          <span :title="record.displayName || record.username">
            {{ record.displayName || record.username }}
          </span>
        </template>
        <template v-else-if="column.key === 'primaryDept'">
          <div class="flex min-w-0 items-center gap-2">
            <span class="min-w-0 truncate" :title="primaryDeptName(record)">{{
              primaryDeptName(record)
            }}</span>
            <a-tag
              v-if="!record.local"
              class="shrink-0"
              :color="record.primaryMode === 'pending' ? 'orange' : 'default'"
            >
              {{ t(`modes.${record.primaryMode}`) }}
            </a-tag>
          </div>
        </template>
        <a-tag v-else-if="column.key === 'employmentStatus'">
          {{ t(`states.${record.employmentStatus}`) }}
        </a-tag>
        <template v-else-if="column.key === 'account'">
          <a-space wrap>
            <span>{{ record.userId !== '0' ? t('opened') : t('notOpened') }}</span>
            <RouterLink
              v-if="canViewAccounts && record.userId !== '0'"
              class="text-primary"
              :to="{
                name: 'UserManagement',
                query: { userId: record.userId, pageKey: '/system/user' },
              }"
            >
              {{ t('viewAccount') }}
            </RouterLink>
          </a-space>
        </template>
        <TableRowActions
          v-else-if="column.key === 'action' && canManage"
          :items="[
            {
              key: 'editPrimary',
              label: t(record.local ? 'setDepartment' : 'setPrimary'),
              run: () => editPrimary(record),
            },
            {
              key: 'associate',
              label: t('associate'),
              visible: Boolean(!record.local),
              run: () => associate(record),
            },
          ]"
        />
      </template>
      <template #expandedRowRender="{ record }">
        <a-table
          :data-source="record.departments"
          :scroll="{ x: 'max-content' }"
          :row-key="
            (d: { identityId: string; externalDeptId: string }) =>
              `${d.identityId}:${d.externalDeptId}`
          "
          size="small"
          :pagination="false"
          :columns="[
            { title: t('membershipSource'), dataIndex: 'sourceName', width: 200 },
            { title: t('department'), dataIndex: 'deptName', width: 200 },
            { title: t('externalId'), dataIndex: 'externalDeptId', width: 200 },
            { title: t('membershipState'), dataIndex: 'status', width: 150 },
          ]"
        >
          <template #bodyCell="{ column, record: membership }">
            <span v-if="column.dataIndex === 'sourceName' && membership.sourceId === '0'">{{
              t('localSource')
            }}</span>
            <a-tag
              v-else-if="column.dataIndex === 'status'"
              :color="membership.status === 'unresolved' ? 'orange' : 'default'"
            >
              {{ t(`states.${membership.status}`) }}
            </a-tag>
          </template>
        </a-table>
      </template>
    </a-table>
    <a-modal
      centered
      v-model:open="primaryOpen"
      :title="t(selected?.local ? 'setDepartment' : 'setPrimary')"
      :confirm-loading="saving"
      :ok-button-props="{ disabled: primaryLoading }"
      @ok="savePrimary"
    >
      <p class="mb-4 text-muted-foreground">
        {{ t(selected?.local ? 'localDepartmentHelp' : 'primaryHelp') }}
      </p>
      <a-select
        v-model:value="primaryDept"
        class="w-full"
        :loading="primaryLoading"
        :options="[
          { value: '0', label: t(selected?.local ? 'unassigned' : 'modes.pending') },
          ...primaryOptions,
        ]"
      />
    </a-modal>
    <a-modal
      centered
      v-model:open="associateOpen"
      :title="t('associate')"
      :confirm-loading="saving"
      :ok-button-props="{ disabled: !target }"
      @ok="saveAssociation"
    >
      <p class="mb-4">
        {{ t('associateHelp') }}
      </p>
      <p class="mb-3 text-muted-foreground">
        {{ selected?.displayName }} · {{ selected?.sourceName }}
      </p>
      <a-select
        v-model:value="target"
        show-search
        :filter-option="false"
        :loading="targetBusy"
        class="w-full"
        :placeholder="t('target')"
        :options="
          candidates.map((e) => ({
            value: e.id,
            label: `${e.displayName} · ${e.sourceName} · ${e.username}`,
          }))
        "
        @search="findCandidates"
      />
    </a-modal>
  </template>
  <template v-else>
    <h4 v-if="split" class="mb-4 font-medium">{{ t('title') }}</h4>
    <a-empty :description="t('noPermission')" />
  </template>
</template>

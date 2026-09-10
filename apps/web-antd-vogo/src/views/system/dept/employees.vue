<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { RouterLink } from 'vue-router';

import { useAccess } from '@vben/access';

import { message } from 'ant-design-vue';

import {
  associateEmployeeApi,
  type Employee,
  getEmployeesApi,
  setEmployeePrimaryApi,
} from '#/api/system/identity-source';
import { $t } from '#/locales';
defineOptions({ name: 'DirectoryEmployees' });
const props = defineProps<{ deptId?: string; sourceId?: string }>();
const t = (key: string) => $t(`identity.employees.${key}`);
const { hasAccessByCodes } = useAccess();
const canView = computed(() => hasAccessByCodes(['system:identity-source:list']));
const canViewAccounts = computed(() => hasAccessByCodes(['system:user:list']));
const busy = ref(false);
const canManage = ref(false);
const keyword = ref('');
const pending = ref(false);
const rows = ref<Employee[]>([]);
const page = ref(1);
const total = ref(0);
let request = 0;
async function load() {
  if (!canView.value) return;
  const seq = ++request;
  busy.value = true;
  try {
    const data = await getEmployeesApi({
      deptId: props.deptId,
      sourceId: props.sourceId,
      page: page.value,
      pageSize: 20,
      keyword: keyword.value,
      pending: pending.value,
    });
    if (seq !== request) return;
    rows.value = data.items.map((item) => ({ ...item, userIds: [...new Set(item.userIds)] }));
    total.value = data.total;
    canManage.value = data.canManage;
  } finally {
    if (seq === request) busy.value = false;
  }
}
function search() {
  page.value = 1;
  void load();
}
watch(() => [props.deptId, props.sourceId], search, { immediate: true });
const columns = computed(() => [
  { key: 'displayName', dataIndex: 'displayName', title: t('displayName'), width: 150 },
  { key: 'sourceName', dataIndex: 'sourceName', title: t('sourceName'), width: 150 },
  { key: 'primaryDept', dataIndex: 'primaryDept', title: t('primaryDept'), width: 200 },
  {
    key: 'employmentStatus',
    dataIndex: 'employmentStatus',
    title: t('employmentStatus'),
    width: 150,
  },
  { key: 'account', dataIndex: 'account', title: t('account'), width: 200 },
  { key: 'action', dataIndex: 'action', title: t('action'), width: 190, fixed: 'right' as const },
]);
const primaryDept = ref('0');
const primaryOpen = ref(false);
const saving = ref(false);
const selected = ref<Employee>();
const primaryOptions = computed(() => {
  const seen = new Set<string>();
  return (selected.value?.departments || [])
    .filter(
      (d) => d.status === 'active' && d.deptId !== '0' && !seen.has(d.deptId) && seen.add(d.deptId),
    )
    .map((d) => ({ value: d.deptId, label: d.deptName }));
});
function editPrimary(item: Employee) {
  selected.value = item;
  primaryDept.value = item.primaryDeptId;
  primaryOpen.value = true;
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
    await load();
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
      candidates.value = data.items.filter((e) => e.id !== selected.value?.id);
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
    await load();
  } finally {
    saving.value = false;
  }
}
</script>
<template>
  <template v-if="canView">
    <div class="mb-4 flex flex-wrap items-center gap-3">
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
      <a-button @click="load">
        {{ $t('identity.refresh') }}
      </a-button>
    </div>
    <a-table
      :data-source="rows"
      :columns="columns"
      row-key="id"
      :loading="busy"
      :scroll="{ x: 1000 }"
      :pagination="{ current: page, pageSize: 20, total, showSizeChanger: false }"
      @change="
        (p: { current?: number }) => {
          page = p.current || 1;
          load();
        }
      "
    >
      <template #bodyCell="{ column, record }">
        <template v-if="column.key === 'primaryDept'">
          <span>{{
            record.departments.find((d: { deptId: string }) => d.deptId === record.primaryDeptId)
              ?.deptName || '—'
          }}</span>
          <a-tag class="ml-2" :color="record.primaryMode === 'pending' ? 'orange' : 'default'">
            {{ t(`modes.${record.primaryMode}`) }}
          </a-tag>
        </template>
        <a-tag v-else-if="column.key === 'employmentStatus'">
          {{ t(`states.${record.employmentStatus}`) }}
        </a-tag>
        <template v-else-if="column.key === 'account'">
          <a-space wrap>
            <span>{{ record.userIds.length ? t('opened') : t('notOpened') }}</span>
            <template v-if="canViewAccounts">
              <RouterLink
                v-for="userId in record.userIds"
                :key="userId"
                class="text-primary"
                :to="{ name: 'UserManagement', query: { userId, pageKey: '/system/user' } }"
              >
                {{ t('viewAccount') }}{{ record.userIds.length > 1 ? ` ${userId}` : '' }}
              </RouterLink>
            </template>
          </a-space>
        </template>
        <a-space v-else-if="column.key === 'action' && canManage">
          <a-button type="link" size="small" @click="editPrimary(record)">
            {{ t('setPrimary') }}
          </a-button>
          <a-button type="link" size="small" @click="associate(record)">
            {{ t('associate') }}
          </a-button>
        </a-space>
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
            { title: t('membershipSource'), dataIndex: 'sourceName', width: 180 },
            { title: t('department'), dataIndex: 'deptName', width: 200 },
            { title: t('externalId'), dataIndex: 'externalDeptId', width: 200 },
            { title: t('membershipState'), dataIndex: 'status', width: 100 },
          ]"
        >
          <template #bodyCell="{ column, record: membership }">
            <a-tag
              v-if="column.dataIndex === 'status'"
              :color="membership.status === 'unresolved' ? 'orange' : 'default'"
            >
              {{ t(`states.${membership.status}`) }}
            </a-tag>
          </template>
        </a-table>
      </template>
    </a-table>
    <a-modal
      v-model:open="primaryOpen"
      :title="t('setPrimary')"
      :confirm-loading="saving"
      @ok="savePrimary"
    >
      <p class="mb-4 text-muted-foreground">
        {{ t('primaryHelp') }}
      </p>
      <a-select
        v-model:value="primaryDept"
        class="w-full"
        :options="[{ value: '0', label: t('modes.pending') }, ...primaryOptions]"
      />
    </a-modal>
    <a-modal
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
  <a-empty v-else :description="t('noPermission')" />
</template>

<script lang="ts" setup>
import { computed, onMounted, reactive, ref } from 'vue';

import { message, Modal } from 'ant-design-vue';

import {
  deleteRoleApi,
  getRoleListApi,
  type RoleApi,
  type RoleEffectiveStatus,
  setRoleStatusApi,
} from '#/api/system/role';
import { $t } from '#/locales';

import RoleEdit from './edit.vue';

defineOptions({ name: 'RoleManagement' });

const loading = ref(false);
const dataSource = ref<RoleApi.Item[]>([]);
const editOpen = ref(false);
const editRecord = ref<RoleApi.Item | undefined>();
const pagination = reactive({
  current: 1,
  pageSize: 10,
  total: 0,
});
const searchForm = reactive({
  effectiveStatus: undefined as RoleEffectiveStatus | undefined,
  name: '',
  status: undefined as number | undefined,
});

const columns = computed(() => [
  { dataIndex: 'name', title: $t('system.texts.roleName'), width: 200 },
  { dataIndex: 'code', title: $t('system.texts.roleCode'), width: 180 },
  { dataIndex: 'dataScope', title: $t('system.texts.dataScope'), width: 150 },
  { dataIndex: 'status', title: $t('system.texts.enabledStatus'), width: 110 },
  { dataIndex: 'effectiveStatus', title: $t('system.texts.effectiveStatus'), width: 110 },
  { ellipsis: true, key: 'validity', title: $t('system.texts.roleValidity'), width: 220 },
  { dataIndex: 'sort', title: $t('system.texts.sortOrder'), width: 80 },
  { dataIndex: 'createdAt', title: $t('system.texts.createdAt'), width: 180 },
  { fixed: 'right' as const, key: 'action', title: $t('system.texts.actions'), width: 160 },
]);

const effectiveStatusMeta = computed<Record<RoleEffectiveStatus, { color: string; text: string }>>(
  () => ({
    active: { color: 'success', text: $t('system.texts.effective') },
    disabled: { color: 'default', text: $t('system.texts.disabled2') },
    expired: { color: 'error', text: $t('system.texts.expired') },
    notStarted: { color: 'processing', text: $t('system.texts.notYetEffective') },
  }),
);

function getEffectiveStatusMeta(status?: RoleEffectiveStatus) {
  return status
    ? effectiveStatusMeta.value[status]
    : { color: 'default', text: $t('system.texts.unknown') };
}

function formatValidity(record: RoleApi.Item) {
  if (!record.validFrom && !record.validUntil) {
    return $t('system.texts.permanent');
  }
  return $t('system.texts.arg0ToArg1', {
    arg0: record.validFrom || $t('system.texts.unlimited'),
    arg1: record.validUntil || $t('system.texts.unlimited'),
  });
}

function dataScopeLabel(scope: number) {
  const labels: Record<number, string> = {
    1: $t('system.texts.allData'),
    2: $t('system.texts.thisDepartment'),
    3: $t('system.texts.thisDepartmentAndItsSubdepartments'),
    4: $t('system.texts.selfOnly'),
  };
  return labels[scope] || $t('system.texts.unknown');
}

async function loadData() {
  loading.value = true;
  try {
    const data = await getRoleListApi({
      effectiveStatus: searchForm.effectiveStatus,
      name: searchForm.name || undefined,
      page: pagination.current,
      pageSize: pagination.pageSize,
      status: searchForm.status,
    });
    dataSource.value = data.items;
    pagination.total = data.total;
  } finally {
    loading.value = false;
  }
}

function handleTableChange(pag: any) {
  pagination.current = pag.current;
  pagination.pageSize = pag.pageSize;
  loadData();
}

function handleSearch() {
  pagination.current = 1;
  loadData();
}

function handleReset() {
  searchForm.name = '';
  searchForm.status = undefined;
  searchForm.effectiveStatus = undefined;
  pagination.current = 1;
  loadData();
}

function handleAdd() {
  editRecord.value = undefined;
  editOpen.value = true;
}

function handleEdit(record: RoleApi.Item) {
  editRecord.value = record;
  editOpen.value = true;
}

function handleDelete(record: RoleApi.Item) {
  Modal.confirm({
    content: $t('system.texts.deleteRoleArg0', { arg0: record.name }),
    title: $t('system.texts.confirmDeletion'),
    async onOk() {
      await deleteRoleApi([record.id]);
      message.success($t('system.texts.operationSuccessful'));
      await loadData();
    },
  });
}

async function handleStatusChange(record: RoleApi.Item, checked: boolean) {
  const status = checked ? 1 : 2;
  try {
    await setRoleStatusApi(record.id, status);
    message.success($t('system.texts.operationSuccessful'));
    await loadData();
  } catch {
    // Restore the previous status.
  }
}

function handleSuccess() {
  loadData();
}

onMounted(() => {
  loadData();
});
</script>

<template>
  <div class="p-4">
    <a-card class="mb-4">
      <a-form layout="inline">
        <a-form-item :label="$t('system.texts.roleName')">
          <a-input
            v-model:value="searchForm.name"
            allow-clear
            :placeholder="$t('system.texts.enterARoleName')"
          />
        </a-form-item>
        <a-form-item :label="$t('system.texts.enabledStatus')">
          <a-select
            v-model:value="searchForm.status"
            :style="{ width: '120px' }"
            allow-clear
            :placeholder="$t('system.texts.select')"
          >
            <a-select-option :value="1">{{ $t('system.texts.active') }}</a-select-option>
            <a-select-option :value="2">{{ $t('system.texts.disabled') }}</a-select-option>
          </a-select>
        </a-form-item>
        <a-form-item :label="$t('system.texts.effectiveStatus')">
          <a-select
            v-model:value="searchForm.effectiveStatus"
            :style="{ width: '130px' }"
            allow-clear
            :placeholder="$t('system.texts.select')"
          >
            <a-select-option value="active">{{ $t('system.texts.effective') }}</a-select-option>
            <a-select-option value="notStarted">
              {{ $t('system.texts.notYetEffective') }}
            </a-select-option>
            <a-select-option value="expired">{{ $t('system.texts.expired') }}</a-select-option>
            <a-select-option value="disabled">{{ $t('system.texts.disabled2') }}</a-select-option>
          </a-select>
        </a-form-item>
        <a-form-item>
          <a-button type="primary" @click="handleSearch">{{ $t('system.texts.search2') }}</a-button>
          <a-button class="ml-2" @click="handleReset">{{ $t('system.texts.reset') }}</a-button>
        </a-form-item>
      </a-form>
    </a-card>

    <a-card>
      <div class="mb-4 flex items-center justify-between">
        <span class="text-lg font-medium">{{ $t('system.texts.roleManagement') }}</span>
        <a-button type="primary" @click="handleAdd">{{ $t('system.texts.addRole') }}</a-button>
      </div>
      <a-table
        :scroll="{ x: 'max-content' }"
        :columns="columns"
        :data-source="dataSource"
        :loading="loading"
        :pagination="{
          current: pagination.current,
          pageSize: pagination.pageSize,
          total: pagination.total,
          showSizeChanger: true,
          showTotal: (total: number) => $t('system.texts.arg0Items', { arg0: total }),
        }"
        row-key="id"
        size="middle"
        @change="handleTableChange"
      >
        <template #bodyCell="{ column, record }">
          <template v-if="column.dataIndex === 'status'">
            <a-switch
              :checked="record.status === 1"
              :disabled="record.code === 'superadmin'"
              :checked-children="$t('system.texts.active')"
              :un-checked-children="$t('system.texts.disabled')"
              @change="(checked: boolean) => handleStatusChange(record, checked)"
            />
          </template>
          <template v-if="column.dataIndex === 'name'">
            <a-space>
              <span>{{ record.name }}</span>
              <a-tag v-if="record.isBuiltin" color="blue">
                {{ $t('system.texts.builtInRole') }}
              </a-tag>
            </a-space>
          </template>
          <template v-if="column.dataIndex === 'dataScope'">
            <a-tag>{{ dataScopeLabel(record.dataScope) }}</a-tag>
          </template>
          <template v-if="column.dataIndex === 'effectiveStatus'">
            <a-tag :color="getEffectiveStatusMeta(record.effectiveStatus).color">
              {{ getEffectiveStatusMeta(record.effectiveStatus).text }}
            </a-tag>
          </template>
          <template v-if="column.key === 'validity'">
            <span>{{ formatValidity(record) }}</span>
          </template>
          <template v-if="column.key === 'action'">
            <a-button size="small" type="link" @click="handleEdit(record)">
              {{ $t('system.texts.edit') }}
            </a-button>
            <a-button
              v-if="!record.isBuiltin"
              danger
              size="small"
              type="link"
              @click="handleDelete(record)"
            >
              {{ $t('system.texts.delete') }}
            </a-button>
          </template>
        </template>
      </a-table>
    </a-card>

    <RoleEdit v-model:open="editOpen" :record="editRecord" @success="handleSuccess" />
  </div>
</template>

<script lang="ts" setup>
import { computed, onMounted, ref } from 'vue';

import { message, Modal } from 'ant-design-vue';

import { deleteDeptApi, type DeptApi, getDeptListApi } from '#/api/system/dept';
import { $t } from '#/locales';

import DeptEdit from './edit.vue';

defineOptions({ name: 'DeptManagement' });

const loading = ref(false);
const dataSource = ref<DeptApi.Item[]>([]);
const editOpen = ref(false);
const editRecord = ref<DeptApi.Item | undefined>();

const columns = computed(() => [
  { dataIndex: 'name', title: $t('system.texts.departmentName'), width: 220 },
  { dataIndex: 'leader', title: $t('system.texts.personInCharge'), width: 120 },
  { dataIndex: 'phone', title: $t('system.texts.contactNumber'), width: 140 },
  { dataIndex: 'email', title: $t('system.texts.email'), width: 180 },
  {
    dataIndex: 'status',
    title: $t('system.texts.status'),
    width: 80,
  },
  { dataIndex: 'sort', title: $t('system.texts.sortOrder'), width: 80 },
  { dataIndex: 'createdAt', title: $t('system.texts.createdAt'), width: 180 },
  { fixed: 'right' as const, key: 'action', title: $t('system.texts.actions'), width: 160 },
]);

async function loadData() {
  loading.value = true;
  try {
    dataSource.value = await getDeptListApi();
  } finally {
    loading.value = false;
  }
}

function handleAdd() {
  editRecord.value = undefined;
  editOpen.value = true;
}

function handleEdit(record: DeptApi.Item) {
  editRecord.value = record;
  editOpen.value = true;
}

function handleDelete(record: DeptApi.Item) {
  Modal.confirm({
    content: $t('system.texts.deleteDepartmentArg0', { arg0: record.name }),
    title: $t('system.texts.confirmDeletion'),
    async onOk() {
      await deleteDeptApi([record.id]);
      message.success($t('system.texts.operationSuccessful'));
      await loadData();
    },
  });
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
    <a-card>
      <div class="mb-4 flex items-center justify-between">
        <span class="text-lg font-medium">{{ $t('system.texts.departmentManagement') }}</span>
        <a-button type="primary" @click="handleAdd">
          {{ $t('system.texts.addDepartment') }}
        </a-button>
      </div>
      <a-table
        :scroll="{ x: 'max-content' }"
        :columns="columns"
        :data-source="dataSource"
        :loading="loading"
        :pagination="false"
        children-column-name="children"
        default-expand-all-rows
        row-key="id"
        size="middle"
      >
        <template #bodyCell="{ column, record }">
          <template v-if="column.dataIndex === 'status'">
            <a-tag :color="record.status === 1 ? 'green' : 'red'">
              {{ record.status === 1 ? $t('system.texts.active') : $t('system.texts.disabled') }}
            </a-tag>
          </template>
          <template v-if="column.key === 'action'">
            <a-button size="small" type="link" @click="handleEdit(record)">
              {{ $t('system.texts.edit') }}
            </a-button>
            <a-button danger size="small" type="link" @click="handleDelete(record)">
              {{ $t('system.texts.delete') }}
            </a-button>
          </template>
        </template>
      </a-table>
    </a-card>

    <DeptEdit v-model:open="editOpen" :record="editRecord" @success="handleSuccess" />
  </div>
</template>

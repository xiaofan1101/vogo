<script lang="ts" setup>
import { computed, onMounted, ref } from 'vue';

import { message, Modal } from 'ant-design-vue';

import { deleteMenuApi, getMenuListApi, type MenuApi } from '#/api/system/menu';
import { $t } from '#/locales';
import { localizeBuiltInMenuTitle } from '#/utils/navigation';

import MenuEdit from './edit.vue';

defineOptions({ name: 'MenuManagement' });

const loading = ref(false);
const dataSource = ref<MenuApi.Item[]>([]);
const editOpen = ref(false);
const editRecord = ref<MenuApi.Item | undefined>();

/** Menu type labels. */
const menuTypeMap = computed<Record<number, string>>(() => ({
  0: $t('system.texts.directory'),
  1: $t('system.texts.menu'),
  2: $t('system.texts.button'),
}));

const columns = computed(() => [
  { dataIndex: 'title', title: $t('system.texts.menuTitle'), width: 200 },
  { dataIndex: 'name', title: $t('system.texts.menuName'), width: 160 },
  { dataIndex: 'icon', title: $t('system.texts.icon'), width: 160 },
  { dataIndex: 'type', title: $t('system.texts.type'), width: 80 },
  { dataIndex: 'path', title: $t('system.texts.routePath'), width: 180 },
  { dataIndex: 'component', title: $t('system.texts.componentPath'), width: 200 },
  { dataIndex: 'authCode', title: $t('system.texts.permissionIdentifier'), width: 160 },
  { dataIndex: 'status', title: $t('system.texts.status'), width: 80 },
  { dataIndex: 'sort', title: $t('system.texts.sortOrder'), width: 80 },
  { fixed: 'right' as const, key: 'action', title: $t('system.texts.actions'), width: 160 },
]);

async function loadData() {
  loading.value = true;
  try {
    dataSource.value = await getMenuListApi();
  } finally {
    loading.value = false;
  }
}

function handleAdd() {
  editRecord.value = undefined;
  editOpen.value = true;
}

function handleEdit(record: MenuApi.Item) {
  editRecord.value = record;
  editOpen.value = true;
}

function handleDelete(record: MenuApi.Item) {
  Modal.confirm({
    content: $t('system.texts.deleteMenuArg0', {
      arg0: localizeBuiltInMenuTitle(record),
    }),
    title: $t('system.texts.confirmDeletion'),
    async onOk() {
      await deleteMenuApi([record.id]);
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
        <span class="text-lg font-medium">{{ $t('system.texts.menuManagement') }}</span>
        <a-button type="primary" @click="handleAdd">{{ $t('system.texts.addMenu') }}</a-button>
      </div>
      <a-table
        :columns="columns"
        :data-source="dataSource"
        :loading="loading"
        :pagination="false"
        :scroll="{ x: 1400 }"
        children-column-name="children"
        default-expand-all-rows
        row-key="id"
        size="middle"
      >
        <template #bodyCell="{ column, record }">
          <template v-if="column.dataIndex === 'title'">
            {{ localizeBuiltInMenuTitle(record) }}
          </template>
          <template v-else-if="column.dataIndex === 'type'">
            <a-tag :color="record.type === 0 ? 'blue' : record.type === 1 ? 'green' : 'orange'">
              {{ menuTypeMap[record.type as number] }}
            </a-tag>
          </template>
          <template v-else-if="column.dataIndex === 'status'">
            <a-tag :color="record.status === 1 ? 'green' : 'red'">
              {{ record.status === 1 ? $t('system.texts.active') : $t('system.texts.disabled') }}
            </a-tag>
          </template>
          <template v-else-if="column.key === 'action'">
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

    <MenuEdit v-model:open="editOpen" :record="editRecord" @success="handleSuccess" />
  </div>
</template>

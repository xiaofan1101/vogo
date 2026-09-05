<script lang="ts" setup>
import { computed, onMounted, reactive, ref } from 'vue';

import { getSystemMigrationApi, type SystemStatusApi } from '#/api/system/status';
import { $t } from '#/locales';

defineOptions({ name: 'SystemMigration' });

const loading = ref(false);
const dataSource = ref<SystemStatusApi.MigrationItem[]>([]);
const pagination = reactive({ current: 1, pageSize: 20, total: 0 });
const searchForm = reactive({ status: '', tenantId: '' });

const columns = computed(() => [
  { dataIndex: 'tenantId', title: $t('system.texts.tenantId'), width: 160 },
  { dataIndex: 'schemaName', title: 'Schema', width: 160 },
  { dataIndex: 'version', title: $t('system.texts.version'), width: 120 },
  { dataIndex: 'error', title: $t('system.texts.errorMessage'), ellipsis: true, width: 320 },
  { dataIndex: 'status', title: $t('system.texts.status'), width: 100 },
  { dataIndex: 'updatedAt', title: $t('system.texts.updatedAt'), width: 180 },
]);

async function loadData() {
  loading.value = true;
  try {
    const data = await getSystemMigrationApi({
      page: pagination.current,
      pageSize: pagination.pageSize,
      status: searchForm.status || undefined,
      tenantId: searchForm.tenantId || undefined,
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

onMounted(loadData);
</script>

<template>
  <div class="p-4">
    <a-card class="mb-4">
      <a-form layout="inline">
        <a-form-item :label="$t('system.texts.tenantId')">
          <a-input v-model:value="searchForm.tenantId" allow-clear />
        </a-form-item>
        <a-form-item :label="$t('system.texts.status')">
          <a-select v-model:value="searchForm.status" allow-clear style="width: 140px">
            <a-select-option value="success">success</a-select-option>
            <a-select-option value="failed">failed</a-select-option>
          </a-select>
        </a-form-item>
        <a-form-item>
          <a-button type="primary" @click="loadData">{{ $t('system.texts.search2') }}</a-button>
        </a-form-item>
      </a-form>
    </a-card>
    <a-card :title="$t('system.texts.migrationStatus')">
      <a-table
        :scroll="{ x: 'max-content' }"
        :columns="columns"
        :data-source="dataSource"
        :loading="loading"
        :pagination="{
          current: pagination.current,
          pageSize: pagination.pageSize,
          total: pagination.total,
        }"
        row-key="tenantId"
        size="middle"
        @change="handleTableChange"
      >
        <template #bodyCell="{ column, record }">
          <template v-if="column.dataIndex === 'status'">
            <a-tag :color="record.status === 'success' ? 'green' : 'red'">
              {{ record.status }}
            </a-tag>
          </template>
        </template>
      </a-table>
    </a-card>
  </div>
</template>

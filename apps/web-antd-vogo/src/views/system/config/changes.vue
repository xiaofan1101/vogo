<script lang="ts" setup>
import type { ConfigApi } from '#/api/system/config';

import { computed, reactive, ref, watch } from 'vue';

import { getConfigChangesApi } from '#/api/system/config';
import ListRefreshButton from '#/components/list-refresh-button.vue';
import { $t } from '#/locales';
import { renderDateTimeCell } from '#/utils/date-time-cell';

import { configChangeValue } from './config-change-value';

defineOptions({ name: 'ConfigChanges' });

const props = defineProps<{ settings: ConfigApi.Setting[] }>();
const open = defineModel<boolean>('open', { default: false });

const PAGE_SIZE = 20;
const loading = ref(false);
const rows = ref<ConfigApi.Change[]>([]);
const key = ref<string>();
const pagination = reactive({ current: 1, pageSize: PAGE_SIZE, total: 0 });

const keyOptions = computed(() =>
  props.settings.map((item) => ({ label: item.name, value: item.key })),
);
const columns = computed(() => [
  { key: 'name', title: $t('system.texts.configItem'), width: 200 },
  { key: 'oldValue', title: $t('system.texts.oldValue'), width: 200 },
  { key: 'newValue', title: $t('system.texts.newValue'), width: 200 },
  { dataIndex: 'createdByName', title: $t('system.texts.changedBy'), width: 140 },
  {
    customRender: renderDateTimeCell,
    dataIndex: 'createdAt',
    title: $t('system.texts.changedAt'),
    width: 180,
  },
]);

async function loadData() {
  loading.value = true;
  try {
    const data = await getConfigChangesApi({
      key: key.value,
      page: pagination.current,
      pageSize: pagination.pageSize,
    });
    rows.value = data.items;
    pagination.total = data.total;
  } finally {
    loading.value = false;
  }
}

function handleSearch() {
  pagination.current = 1;
  loadData();
}

function handleTableChange(page: { current?: number; pageSize?: number }) {
  pagination.current = page.current ?? 1;
  pagination.pageSize = page.pageSize ?? PAGE_SIZE;
  loadData();
}

watch(open, (value) => {
  if (!value) return;
  key.value = undefined;
  pagination.current = 1;
  loadData();
});
</script>

<template>
  <a-drawer v-model:open="open" :title="$t('system.texts.configChanges')" width="min(960px, 96vw)">
    <a-space class="mb-4">
      <a-select
        v-model:value="key"
        allow-clear
        option-filter-prop="label"
        :options="keyOptions"
        :placeholder="$t('system.texts.configItem')"
        show-search
        style="width: 260px"
        @change="handleSearch"
      />
      <ListRefreshButton :loading="loading" @click="loadData" />
    </a-space>
    <a-table
      :columns="columns"
      :data-source="rows"
      :loading="loading"
      :pagination="pagination"
      :scroll="{ x: 'max-content' }"
      row-key="id"
      size="small"
      @change="handleTableChange"
    >
      <template #bodyCell="{ column, record }">
        <template v-if="column.key === 'name'">{{ record.name }}</template>
        <template v-else-if="column.key === 'oldValue' || column.key === 'newValue'">
          <!-- 协议正文可能有几万字，表格里只显示开头几行。 -->
          <span class="config-change-value">
            {{
              configChangeValue(
                column.key === 'oldValue' ? record.oldValue : record.newValue,
                record.secret,
              )
            }}
          </span>
        </template>
      </template>
    </a-table>
  </a-drawer>
</template>

<style scoped>
.config-change-value {
  display: -webkit-box;
  max-width: 320px;
  overflow: hidden;
  -webkit-line-clamp: 3;
  word-break: break-all;
  white-space: pre-wrap;
  -webkit-box-orient: vertical;
}
</style>

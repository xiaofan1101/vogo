<script lang="ts" setup>
import type { ConfigApi } from '#/api/system/config';

import { computed, reactive, ref, watch } from 'vue';

import { getConfigChangesApi } from '#/api/system/config';
import ListRefreshButton from '#/components/list-refresh-button.vue';
import TableExportScope from '#/components/table-export-scope.vue';
import { useListQuery } from '#/composables/use-list-query';
import { useTableExportSelection } from '#/composables/use-table-batch-selection';
import { $t } from '#/locales';
import { renderDateTimeCell } from '#/utils/date-time-cell';

import { configChangeValue } from './config-change-value';

defineOptions({ name: 'ConfigChanges' });

const props = defineProps<{ settings: ConfigApi.Setting[] }>();

const open = defineModel<boolean>('open', { default: false });

const PAGE_SIZE = 20;
const loading = ref(false);
const rows = ref<ConfigApi.Change[]>([]);
const exportSelection = useTableExportSelection(() => rows.value.map((row) => row.id));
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
  const isCurrent = beginRequest();
  loading.value = true;
  try {
    const data = await getConfigChangesApi({
      key: applied.value.key,
      page: pagination.current,
      pageSize: pagination.pageSize,
    });
    if (!isCurrent()) return;
    rows.value = data.items;
    pagination.total = data.total;
  } finally {
    if (isCurrent()) loading.value = false;
  }
}

const {
  applied,
  beginRequest,
  search: handleSearch,
  refresh,
} = useListQuery({
  filters: () => ({ key: key.value }),
  pagination,
  load: loadData,
  clearSelection: exportSelection.clearSelection,
});

function handleTableChange(page: { current?: number; pageSize?: number }) {
  pagination.current = page.current ?? 1;
  pagination.pageSize = page.pageSize ?? PAGE_SIZE;
  loadData();
}

watch(
  open,
  (value) => {
    rows.value = [];
    pagination.total = 0;
    if (!value) {
      beginRequest();
      exportSelection.clearSelection();
      loading.value = false;
      return;
    }
    key.value = undefined;
    handleSearch();
  },
  { immediate: true },
);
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
      <ListRefreshButton :loading="loading" @click="refresh" />
    </a-space>
    <TableExportScope :selection="exportSelection" v-slot="{ rowSelection }">
      <a-table
        :row-selection="rowSelection"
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
    </TableExportScope>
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

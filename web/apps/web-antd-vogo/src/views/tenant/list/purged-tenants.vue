<script lang="ts" setup>
import type { TenantApi } from '#/api/tenant/tenant';

import { computed, reactive, ref, watch } from 'vue';

import { getPurgedTenantListApi } from '#/api/tenant/tenant';
import TableRowActions from '#/components/table-row-actions.vue';
import { $t } from '#/locales';
import { createActionColumn } from '#/utils/action-column';
import { renderDateTimeCell } from '#/utils/date-time-cell';
import { LIST_WIDTH } from '#/utils/list-column-width';

defineOptions({ name: 'TenantPurgedList' });

const emit = defineEmits<{
  /** 用这个租户的原租户号重新开通：列表页打开新增表单，租户号和名称预填。 */
  reprovision: [tenant: TenantApi.PurgedItem];
}>();

const open = defineModel<boolean>('open', { default: false });

const loading = ref(false);
const items = ref<TenantApi.PurgedItem[]>([]);
const keyword = ref('');
const pagination = reactive({ current: 1, pageSize: 10, total: 0 });

const columns = computed(() => [
  { dataIndex: 'id', ellipsis: true, title: $t('tenant.common.tenantId'), width: LIST_WIDTH.id },
  {
    dataIndex: 'name',
    ellipsis: true,
    title: $t('tenant.list.name'),
    width: LIST_WIDTH.tenantName,
  },
  {
    customRender: renderDateTimeCell,
    dataIndex: 'archivedAt',
    title: $t('tenant.list.archivedAt'),
    width: LIST_WIDTH.dateTime,
  },
  createActionColumn(1, 120),
]);

async function load() {
  loading.value = true;
  try {
    const data = await getPurgedTenantListApi({
      keyword: keyword.value || undefined,
      page: pagination.current,
      pageSize: pagination.pageSize,
    });
    items.value = data.items;
    pagination.total = data.total;
  } finally {
    loading.value = false;
  }
}

function handleSearch() {
  pagination.current = 1;
  void load();
}

function handleTableChange(page: { current?: number; pageSize?: number }) {
  pagination.current = page.current ?? 1;
  pagination.pageSize = page.pageSize ?? pagination.pageSize;
  void load();
}

function handleReprovision(record: TenantApi.PurgedItem) {
  open.value = false;
  emit('reprovision', record);
}

watch(open, (value) => {
  if (value) {
    keyword.value = '';
    pagination.current = 1;
    void load();
  }
});
</script>

<template>
  <a-modal v-model:open="open" :footer="null" :title="$t('tenant.list.purgedTenants')" :width="760">
    <a-alert class="mb-4" :message="$t('tenant.list.purgedHint')" show-icon type="info" />
    <a-input-search
      v-model:value="keyword"
      allow-clear
      class="mb-4"
      :placeholder="$t('tenant.list.purgedSearch')"
      @search="handleSearch"
    />
    <a-table
      :columns="columns"
      :data-source="items"
      :loading="loading"
      :pagination="{
        current: pagination.current,
        pageSize: pagination.pageSize,
        total: pagination.total,
      }"
      :scroll="{ x: 'max-content' }"
      row-key="id"
      size="small"
      @change="handleTableChange"
    >
      <template #bodyCell="{ column, record }">
        <template v-if="column.dataIndex === 'id'">
          <span class="font-mono" :title="record.id">{{ record.id }}</span>
        </template>
        <TableRowActions
          v-if="column.key === 'action'"
          :items="[
            {
              key: 'handleReprovision',
              label: $t('tenant.list.reprovision'),
              access: 'tenant:edit',
              run: () => handleReprovision(record as TenantApi.PurgedItem),
            },
          ]"
        />
      </template>
    </a-table>
  </a-modal>
</template>

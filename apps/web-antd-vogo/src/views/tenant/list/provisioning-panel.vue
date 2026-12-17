<script lang="ts" setup>
import type { TenantApi } from '#/api/tenant/tenant';

import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue';

import { message, Modal } from 'ant-design-vue';

import {
  cancelTenantProvisionApi,
  getTenantProvisionListApi,
  retryTenantProvisionApi,
} from '#/api/tenant/tenant';
import TableRowActions from '#/components/table-row-actions.vue';
import { $t } from '#/locales';
import { createActionColumn } from '#/utils/action-column';
import { LIST_WIDTH } from '#/utils/list-column-width';

import { finishedProvisions, isCreating, PROVISION_POLL_INTERVAL } from './provisioning';

defineOptions({ name: 'TenantProvisioningPanel' });

const props = defineProps<{
  /** 变化时立即重新读取：列表页在新增租户成功后加一。 */
  refreshKey?: number;
}>();

const emit = defineEmits<{
  /** 有创建中的租户建好了（从列表里消失），列表页刷新租户表格。 */
  completed: [];
}>();

const items = ref<TenantApi.ProvisionItem[]>([]);
let pollTimer: ReturnType<typeof setTimeout> | undefined;
let unmounted = false;

const columns = computed(() => [
  { dataIndex: 'id', ellipsis: true, title: $t('tenant.common.tenantId'), width: LIST_WIDTH.id },
  {
    dataIndex: 'name',
    ellipsis: true,
    title: $t('tenant.list.name'),
    width: LIST_WIDTH.tenantName,
  },
  { dataIndex: 'state', title: $t('tenant.list.provisionState'), width: 120 },
  { dataIndex: 'error', ellipsis: true, title: $t('tenant.list.provisionError'), width: 320 },
  createActionColumn(2, 200),
]);

function stopPolling() {
  if (pollTimer !== undefined) {
    clearTimeout(pollTimer);
    pollTimer = undefined;
  }
}

/** 读取创建中和创建失败的租户；还有创建中的就 3 秒后再读。 */
async function load() {
  stopPolling();
  try {
    const data = await getTenantProvisionListApi();
    const next = data.items ?? [];
    const finished = finishedProvisions(items.value, next);
    items.value = next;
    if (finished.length > 0) emit('completed');
  } catch {
    // 读取失败时保留上次的列表，还有创建中的就到下一轮再读。
  }
  if (!unmounted && items.value.some((item) => isCreating(item))) {
    pollTimer = setTimeout(load, PROVISION_POLL_INTERVAL);
  }
}

async function handleRetry(record: TenantApi.ProvisionItem) {
  await retryTenantProvisionApi(record.id);
  message.success($t('tenant.list.provisionRetried'));
  await load();
}

function handleCancel(record: TenantApi.ProvisionItem) {
  Modal.confirm({
    content: $t('tenant.list.provisionCancelConfirm', { name: record.name }),
    title: $t('tenant.list.provisionCancel'),
    async onOk() {
      await cancelTenantProvisionApi(record.id);
      // 取消的租户从列表里消失不是建好了，先拿掉，免得刷新租户表格。
      items.value = items.value.filter((item) => item.id !== record.id);
      message.success($t('tenant.list.provisionCancelled'));
      await load();
    },
  });
}

watch(
  () => props.refreshKey,
  () => void load(),
);

onMounted(() => void load());

onBeforeUnmount(() => {
  unmounted = true;
  stopPolling();
});
</script>

<template>
  <section v-if="items.length > 0" class="mb-4" data-testid="tenant-provisioning">
    <div class="mb-2 font-medium">{{ $t('tenant.list.provisioningTitle') }}</div>
    <a-table
      :columns="columns"
      :data-source="items"
      :pagination="false"
      :scroll="{ x: 'max-content' }"
      row-key="id"
      size="small"
    >
      <template #bodyCell="{ column, record }">
        <template v-if="column.dataIndex === 'id'">
          <span class="font-mono" :title="record.id">{{ record.id }}</span>
        </template>
        <template v-if="column.dataIndex === 'state'">
          <a-tag :color="record.state === 'failed' ? 'red' : 'processing'">
            {{
              record.state === 'failed'
                ? $t('tenant.list.provisionFailed')
                : $t('tenant.list.provisionCreating')
            }}
          </a-tag>
        </template>
        <template v-if="column.dataIndex === 'error'">
          <span :title="record.error">{{ record.error || '—' }}</span>
        </template>
        <TableRowActions
          v-if="column.key === 'action'"
          :items="[
            {
              key: 'handleRetry',
              label: $t('tenant.list.provisionRetry'),
              access: 'tenant:edit',
              visible: Boolean(record.state === 'failed'),
              run: () => handleRetry(record as TenantApi.ProvisionItem),
            },
            {
              key: 'handleCancel',
              label: $t('tenant.list.provisionCancel'),
              access: 'tenant:edit',
              danger: true,
              run: () => handleCancel(record as TenantApi.ProvisionItem),
            },
          ]"
        />
      </template>
    </a-table>
  </section>
</template>

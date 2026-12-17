<script lang="ts" setup>
import type { AgentManagerApi } from '#/api/agent-manager';

import { computed, onMounted, reactive, ref } from 'vue';

import { useAccess } from '@vben/access';
import { formatDateTime } from '@vben/utils';

import { message, Modal } from 'ant-design-vue';

import {
  approveAgentNodeApi,
  deleteAgentNodeApi,
  drainAgentNodeApi,
  getAgentConnectionsApi,
  getAgentNodesApi,
  getRuntimeEnvironmentOptionsApi,
  setAgentNodeStatusApi,
} from '#/api/agent-manager';
import BusinessDataView from '#/components/business-data-view.vue';
import ListSearchActions from '#/components/list-search-actions.vue';
import TableBatchActions from '#/components/table-batch-actions.vue';
import TableCellTags from '#/components/table-cell-tags.vue';
import TableStatusSwitch from '#/components/table-status-switch.vue';
import { useFieldAccess } from '#/composables/use-field-access';
import { useListQuery } from '#/composables/use-list-query';
import { useTableBatchSelection } from '#/composables/use-table-batch-selection';
import { $t } from '#/locales';
import { createAuditColumns } from '#/utils/audit-columns';
import { LIST_WIDTH } from '#/utils/list-column-width';

defineOptions({ name: 'AgentNodes' });

const { hasAccessByCodes } = useAccess();
const canViewConnections = computed(() => hasAccessByCodes(['agent-manager:connection:list']));

const loading = ref(false);
const items = ref<AgentManagerApi.AgentNode[]>([]);
const environments = ref<AgentManagerApi.RuntimeEnvironmentOption[]>([]);
const connections = ref<AgentManagerApi.AgentConnection[]>([]);
const errorMessage = ref('');
const pagination = reactive({ current: 1, pageSize: 20, total: 0 });
const filters = reactive({
  environmentId: undefined as string | undefined,
  keyword: '',
  status: undefined as AgentManagerApi.NodeStatus | undefined,
});

const environmentOptions = computed(() =>
  environments.value.map((item) => ({
    label: `${item.name} (${item.code})`,
    value: item.id,
  })),
);
const connectionMap = computed(() => {
  const result = new Map<string, AgentManagerApi.AgentConnection>();
  for (const item of connections.value) {
    result.set(`${item.environmentId}:${item.machineId}:${item.agentType}:${item.agentId}`, item);
  }
  return result;
});
const columns = computed(() => [
  {
    fixed: 'left' as const,
    dataIndex: 'name',
    ellipsis: true,
    title: $t('agent-manager.nodes.name'),
    width: 230,
  },
  {
    dataIndex: 'machineId',
    ellipsis: true,
    title: $t('agent-manager.nodes.machineId'),
    width: 220,
  },
  { dataIndex: 'agentId', ellipsis: true, title: $t('agent-manager.nodes.agentId'), width: 220 },
  {
    dataIndex: 'environmentName',
    ellipsis: true,
    title: $t('agent-manager.common.environment'),
    width: 190,
  },
  { dataIndex: 'runtime', title: $t('agent-manager.nodes.runtime'), width: 210 },
  { dataIndex: 'labels', title: $t('agent-manager.nodes.labels'), width: 260 },
  { dataIndex: 'slots', title: $t('agent-manager.nodes.slots'), width: 180 },
  { dataIndex: 'configRevision', title: $t('agent-manager.configuration.revision'), width: 190 },
  { dataIndex: 'connection', title: $t('agent-manager.nodes.connection'), width: 200 },
  {
    dataIndex: 'lastSeenAt',
    title: $t('agent-manager.nodes.lastSeen'),
    width: LIST_WIDTH.dateTime,
  },
  { dataIndex: 'status', title: $t('agent-manager.common.status'), width: 110 },
  ...createAuditColumns(),
  { fixed: 'right' as const, key: 'action', title: $t('agent-manager.common.actions'), width: 210 },
]);
const channelColumns = computed(() => [
  { dataIndex: 'channel', title: $t('agent-manager.nodes.channel'), width: 130 },
  { dataIndex: 'connected', title: $t('agent-manager.nodes.channelStatus'), width: 150 },
  {
    dataIndex: 'connectedAt',
    title: $t('agent-manager.nodes.connectedAt'),
    width: LIST_WIDTH.dateTime,
  },
  {
    dataIndex: 'lastSeenAt',
    title: $t('agent-manager.nodes.channelLastSeen'),
    width: LIST_WIDTH.dateTime,
  },
  { dataIndex: 'remoteAddress', title: $t('agent-manager.nodes.remoteAddress'), width: 220 },
]);
const {
  clearSelection: clearBatchSelection,
  handleBatchDelete,
  handleBatchStatus,
  loadingAction: batchLoadingAction,
  rowSelection: batchRowSelection,
  selectedRowKeys: batchSelectedRowKeys,
  selectedRows: batchSelectedRows,
} = useTableBatchSelection<AgentManagerApi.AgentNode>({
  deleteRequest: deleteAgentNodeApi,
  onSuccess: loadData,
  statusRequest: setAgentNodeStatusApi,
});

function connectionFor(node: AgentManagerApi.AgentNode) {
  return connectionMap.value.get(
    `${node.environmentId}:${node.machineId}:${node.agentType}:${node.agentId}`,
  );
}

function statusColor(status: AgentManagerApi.NodeStatus) {
  return {
    disabled: 'default',
    draining: 'orange',
    offline: 'default',
    online: 'green',
    pending: 'blue',
    revoked: 'red',
  }[status];
}

async function loadOptions() {
  const result = await getRuntimeEnvironmentOptionsApi();
  environments.value = result.items;
}

async function loadData() {
  loading.value = true;
  errorMessage.value = '';
  try {
    const requests: [
      Promise<AgentManagerApi.PageResult<AgentManagerApi.AgentNode>>,
      Promise<{ items: AgentManagerApi.AgentConnection[] }> | undefined,
    ] = [
      getAgentNodesApi({
        environmentId: applied.value.environmentId,
        keyword: applied.value.keyword || undefined,
        page: pagination.current,
        pageSize: pagination.pageSize,
        status: applied.value.status,
      }),
      canViewConnections.value ? getAgentConnectionsApi() : undefined,
    ];
    const [nodes, live] = await Promise.all([
      requests[0],
      requests[1] ?? Promise.resolve({ items: [] }),
    ]);
    items.value = nodes.items;
    pagination.total = nodes.total;
    connections.value = live.items;
  } catch {
    errorMessage.value = $t('agent-manager.common.loadFailed');
  } finally {
    loading.value = false;
  }
}

const { applied, refresh, search } = useListQuery({
  filters: () => filters,
  load: loadData,
  pagination,
  clearSelection: clearBatchSelection,
});

function reset() {
  filters.environmentId = undefined;
  filters.keyword = '';
  filters.status = undefined;
  search();
}

function tableChange(page: { current: number; pageSize: number }) {
  pagination.current = page.current;
  pagination.pageSize = page.pageSize;
  loadData();
}

async function changeStatus(node: AgentManagerApi.AgentNode, enabled: boolean) {
  await setAgentNodeStatusApi([node.id], enabled);
  message.success($t('agent-manager.common.statusChanged'));
  await loadData();
}

function approve(node: AgentManagerApi.AgentNode) {
  Modal.confirm({
    content: $t('agent-manager.nodes.approveConfirm', {
      agentId: node.agentId,
      machineId: node.machineId,
    }),
    title: $t('agent-manager.nodes.approve'),
    async onOk() {
      await approveAgentNodeApi(node.id);
      message.success($t('agent-manager.nodes.approved'));
      await loadData();
    },
  });
}

async function changeDrain(node: AgentManagerApi.AgentNode, draining: boolean) {
  await drainAgentNodeApi(node.id, draining);
  message.success(
    draining ? $t('agent-manager.nodes.drainStarted') : $t('agent-manager.nodes.resumed'),
  );
  await loadData();
}

function remove(node: AgentManagerApi.AgentNode) {
  Modal.confirm({
    content: $t('agent-manager.nodes.deleteConfirm', { name: node.name || node.agentId }),
    title: $t('agent-manager.common.delete'),
    async onOk() {
      await deleteAgentNodeApi([node.id]);
      // 删掉的行不能留在勾选里，否则之后的批量操作会整批失败。
      clearBatchSelection();
      message.success($t('agent-manager.common.deleted'));
      await loadData();
    },
  });
}

onMounted(async () => {
  // 等选项时表格就显示加载中，免得先闪出空表和「共 0 条」。
  loading.value = true;
  try {
    await loadOptions();
  } finally {
    loading.value = false;
  }
  await loadData();
});

function handleDataViewChange() {
  clearBatchSelection();
  pagination.current = 1;
  void loadData();
}

useFieldAccess('agent-manager:node');
</script>

<template>
  <BusinessDataView
    :title="$t('agent-manager.nodes.title')"
    :description="$t('agent-manager.nodes.description')"
    resource="agent-manager:node"
    @restored="loadData"
    @change="handleDataViewChange"
  >
    <template #search>
      <a-form v-access:code="'agent-manager:node:list'" layout="inline" @submit.prevent="search">
        <a-form-item
          :label="$t('agent-manager.common.keyword')"
          data-field="keyword"
          data-field-query
        >
          <a-input v-model:value="filters.keyword" allow-clear />
        </a-form-item>
        <a-form-item
          :label="$t('agent-manager.common.environment')"
          data-field="environmentId"
          data-field-query
        >
          <a-select
            v-model:value="filters.environmentId"
            :options="environmentOptions"
            allow-clear
            style="width: 230px"
          />
        </a-form-item>
        <a-form-item
          :label="$t('agent-manager.common.status')"
          data-field="status"
          data-field-query
        >
          <a-select
            v-model:value="filters.status"
            :options="
              ['pending', 'online', 'offline', 'draining', 'disabled', 'revoked'].map((value) => ({
                label: $t(`agent-manager.status.${value}`),
                value,
              }))
            "
            allow-clear
            style="width: 150px"
          />
        </a-form-item>
        <a-form-item>
          <ListSearchActions :loading="loading" @reset="reset" @refresh="refresh" />
        </a-form-item>
      </a-form>
    </template>
    <template #batch>
      <div v-access:code="'agent-manager:node:list'" class="flex flex-wrap items-center gap-2">
        <TableBatchActions
          allow-delete
          allow-disable
          :disable-disabled="
            !batchSelectedRows.every((record) => !['pending', 'revoked'].includes(record.status))
          "
          allow-enable
          :enable-disabled="
            !batchSelectedRows.every((record) => !['pending', 'revoked'].includes(record.status))
          "
          delete-access-code="agent-manager:node:delete"
          :loading-action="batchLoadingAction"
          :selected-count="batchSelectedRowKeys.length"
          status-access-code="agent-manager:node:status"
          @clear="clearBatchSelection"
          @delete="handleBatchDelete"
          @disable="handleBatchStatus(false)"
          @enable="handleBatchStatus(true)"
        /></div
    ></template>
    <div v-access:code="'agent-manager:node:list'">
      <a-alert v-if="errorMessage" class="mb-4" :message="errorMessage" show-icon type="error" />

      <a-table
        :columns="columns"
        :data-source="items"
        :loading="loading"
        :pagination="{
          current: pagination.current,
          pageSize: pagination.pageSize,
          showSizeChanger: true,
          total: pagination.total,
        }"
        :scroll="{ x: 'max-content' }"
        :row-selection="batchRowSelection"
        row-key="id"
        @change="tableChange"
      >
        <template #bodyCell="{ column, record }">
          <template v-if="column.dataIndex === 'name'">
            <div class="truncate font-medium" :title="record.name || record.agentId">
              {{ record.name || record.agentId }}
            </div>
            <div class="text-xs text-muted-foreground">{{ record.agentType }}</div>
          </template>
          <template v-else-if="column.dataIndex === 'machineId'">
            <span class="font-mono text-xs" :title="record.machineId">{{ record.machineId }}</span>
          </template>
          <template v-else-if="column.dataIndex === 'agentId'">
            <span class="font-mono text-xs" :title="record.agentId">{{ record.agentId }}</span>
          </template>
          <template v-else-if="column.dataIndex === 'environmentName'">
            <div class="truncate" :title="record.environmentName">{{ record.environmentName }}</div>
            <div
              class="truncate font-mono text-xs text-muted-foreground"
              :title="record.environmentCode"
            >
              {{ record.environmentCode }}
            </div>
          </template>
          <template v-else-if="column.dataIndex === 'runtime'">
            <div>{{ record.hostname || '-' }} · {{ record.ip || '-' }}</div>
            <div class="text-xs text-muted-foreground">
              {{ record.version || '-' }} · {{ record.os || '-' }}/{{ record.arch || '-' }}
            </div>
          </template>
          <template v-else-if="column.dataIndex === 'labels'">
            <TableCellTags :items="record.labels" empty-text="-" />
          </template>
          <template v-else-if="column.dataIndex === 'slots'">
            {{ record.availableSlots }} / {{ record.totalSlots }}
          </template>
          <template v-else-if="column.dataIndex === 'connection'">
            <template v-if="canViewConnections">
              <a-tag :color="connectionFor(record) ? 'green' : 'default'">
                {{
                  connectionFor(record)
                    ? $t('agent-manager.nodes.channelsConnected', {
                        connected: connectionFor(record)?.channels.filter((item) => item.connected)
                          .length,
                        total: connectionFor(record)?.channels.length ?? 0,
                      })
                    : $t('agent-manager.nodes.noConnection')
                }}
              </a-tag>
            </template>
            <span v-else>-</span>
          </template>
          <template v-else-if="column.dataIndex === 'status'">
            <TableStatusSwitch
              v-if="!['pending', 'revoked'].includes(record.status)"
              v-access:code="'agent-manager:node:status'"
              :checked="record.status !== 'disabled'"
              :request="(checked: boolean) => changeStatus(record, checked)"
            />
            <a-tag v-else :color="statusColor(record.status)">
              {{ $t(`agent-manager.status.${record.status}`) }}
            </a-tag>
          </template>
          <template v-else-if="column.dataIndex === 'lastSeenAt'">
            {{ formatDateTime(record.lastSeenAt) || '-' }}
          </template>
          <template v-else-if="column.key === 'action'">
            <a-space :size="2">
              <a-button
                v-if="record.status === 'pending'"
                v-access:code="'agent-manager:node:approve'"
                size="small"
                type="link"
                @click="approve(record)"
              >
                {{ $t('agent-manager.nodes.approve') }}
              </a-button>
              <a-button
                v-if="!['disabled', 'pending', 'revoked'].includes(record.status)"
                v-access:code="'agent-manager:node:drain'"
                size="small"
                type="link"
                @click="changeDrain(record, !record.drainRequested)"
              >
                {{
                  record.drainRequested
                    ? $t('agent-manager.nodes.resume')
                    : $t('agent-manager.nodes.drain')
                }}
              </a-button>
              <a-button
                v-access:code="'agent-manager:node:delete'"
                danger
                size="small"
                type="link"
                @click="remove(record)"
              >
                {{ $t('agent-manager.common.delete') }}
              </a-button>
            </a-space>
          </template>
        </template>
        <template #expandedRowRender="{ record }">
          <div class="space-y-4 py-2">
            <a-descriptions bordered size="small" :column="3">
              <a-descriptions-item :label="$t('agent-manager.nodes.certificateFingerprint')">
                <span class="break-all font-mono text-xs">
                  {{ record.certificateFingerprint || '-' }}
                </span>
              </a-descriptions-item>
              <a-descriptions-item :label="$t('agent-manager.nodes.credentialExpiresAt')">
                {{ formatDateTime(record.credentialExpiresAt) || '-' }}
              </a-descriptions-item>
              <a-descriptions-item :label="$t('agent-manager.nodes.registeredAt')">
                {{ formatDateTime(record.registeredAt) || '-' }}
              </a-descriptions-item>
              <a-descriptions-item :label="$t('agent-manager.nodes.capabilities')" :span="3">
                <a-space :size="[4, 4]" wrap>
                  <a-tag v-for="capability in record.capabilities || []" :key="capability">
                    {{ capability }}
                  </a-tag>
                  <span v-if="!record.capabilities?.length">-</span>
                </a-space>
              </a-descriptions-item>
              <template v-if="canViewConnections && connectionFor(record)">
                <a-descriptions-item :label="$t('agent-manager.nodes.protocolVersion')">
                  {{ connectionFor(record)?.protocolVersion || '-' }}
                </a-descriptions-item>
                <a-descriptions-item :label="$t('agent-manager.nodes.serverNode')">
                  {{ connectionFor(record)?.serverNode || '-' }}
                </a-descriptions-item>
                <a-descriptions-item :label="$t('agent-manager.nodes.connectionFingerprint')">
                  <span class="break-all font-mono text-xs">
                    {{ connectionFor(record)?.certificateFingerprint || '-' }}
                  </span>
                </a-descriptions-item>
              </template>
            </a-descriptions>

            <template v-if="canViewConnections">
              <h3 class="font-medium">{{ $t('agent-manager.nodes.channelDetails') }}</h3>
              <a-table
                :scroll="{ x: 'max-content' }"
                :columns="channelColumns"
                :data-source="connectionFor(record)?.channels ?? []"
                :pagination="false"
                row-key="channel"
                size="small"
              >
                <template #bodyCell="{ column: channelColumn, record: channel }">
                  <template v-if="channelColumn.dataIndex === 'channel'">
                    <span class="font-mono">{{ channel.channel }}</span>
                  </template>
                  <template v-else-if="channelColumn.dataIndex === 'connected'">
                    <a-tag :color="channel.connected ? 'green' : 'default'">
                      {{
                        channel.connected
                          ? $t('agent-manager.nodes.connected')
                          : $t('agent-manager.nodes.disconnected')
                      }}
                    </a-tag>
                  </template>
                  <template
                    v-else-if="['connectedAt', 'lastSeenAt'].includes(channelColumn.dataIndex)"
                  >
                    {{ formatDateTime(channel[channelColumn.dataIndex]) || '-' }}
                  </template>
                  <template v-else>
                    {{ channel[channelColumn.dataIndex] || '-' }}
                  </template>
                </template>
                <template #emptyText>
                  <a-empty :description="$t('agent-manager.nodes.noChannelData')" />
                </template>
              </a-table>
            </template>
          </div>
        </template>
      </a-table>
    </div>
  </BusinessDataView>
</template>

<script lang="ts" setup>
import type { AgentManagerApi } from '#/api/agent-manager';

import { computed, onMounted, reactive, ref, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';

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
import TableRowActions from '#/components/table-row-actions.vue';
import TableStatusSwitch from '#/components/table-status-switch.vue';
import { useFieldAccess } from '#/composables/use-field-access';
import { useListQuery } from '#/composables/use-list-query';
import { useTableBatchSelection } from '#/composables/use-table-batch-selection';
import { $t } from '#/locales';
import { createActionColumn } from '#/utils/action-column';
import { createAuditColumns } from '#/utils/audit-columns';
import { agentTypeLabel } from '#/utils/code-labels';
import { LIST_WIDTH } from '#/utils/list-column-width';
import { joinList } from '#/utils/list-text';

import { summarizeConnections } from './connections';

defineOptions({ name: 'AgentNodes' });

const { hasAccessByCodes } = useAccess();
const canViewConnections = computed(() => hasAccessByCodes(['agent-manager:connection:list']));

const loading = ref(false);
const items = ref<AgentManagerApi.AgentNode[]>([]);
const environments = ref<AgentManagerApi.RuntimeEnvironmentOption[]>([]);
const connections = ref<AgentManagerApi.AgentConnection[]>([]);
const errorMessage = ref('');
const pagination = reactive({ current: 1, pageSize: 20, total: 0 });
const route = useRoute();
const router = useRouter();
const filters = reactive({
  agentType: undefined as AgentManagerApi.AgentType | undefined,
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
const connectionMap = computed(() => summarizeConnections(connections.value));
const columns = computed(() => [
  {
    fixed: 'left' as const,
    dataIndex: 'name',
    ellipsis: true,
    title: $t('agent-manager.nodes.name'),
    width: 230,
  },
  { dataIndex: 'runStatus', title: $t('agent-manager.nodes.runStatus'), width: 130 },
  { dataIndex: 'agentType', title: $t('agent-manager.common.agentType'), width: 140 },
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
  { dataIndex: 'environmentCode', title: $t('listFilter.fields.environmentCode'), width: 180 },
  { dataIndex: 'hostname', title: $t('listColumns.hostname'), width: 200 },
  { dataIndex: 'ip', title: $t('listFilter.ip'), width: LIST_WIDTH.ip },
  { dataIndex: 'version', title: $t('listColumns.version'), width: 140 },
  { dataIndex: 'os', title: $t('system.texts.operatingSystem'), width: 150 },
  { dataIndex: 'arch', title: $t('listColumns.architecture'), width: 150 },
  { dataIndex: 'labels', title: $t('agent-manager.nodes.labels'), width: 260 },
  {
    align: 'right' as const,
    dataIndex: 'availableSlots',
    title: $t('listColumns.availableSlots'),
    width: 150,
  },
  {
    align: 'right' as const,
    dataIndex: 'totalSlots',
    title: $t('listColumns.totalSlots'),
    width: 120,
  },
  { dataIndex: 'configRevision', title: $t('agent-manager.configuration.revision'), width: 230 },
  { dataIndex: 'connection', title: $t('agent-manager.nodes.connection'), width: 200 },
  {
    dataIndex: 'lastSeenAt',
    title: $t('agent-manager.nodes.lastSeen'),
    width: LIST_WIDTH.dateTime,
  },
  { dataIndex: 'status', title: $t('agent-manager.common.status'), width: 110 },
  ...createAuditColumns(),
  createActionColumn(3),
]);
const channelColumns = computed(() => [
  { dataIndex: 'channel', title: $t('agent-manager.nodes.channel'), width: 130 },
  { dataIndex: 'connected', title: $t('agent-manager.nodes.channelStatus'), width: 150 },
  { dataIndex: 'serverNode', title: $t('agent-manager.nodes.serverNode'), width: 220 },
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
  return connectionMap.value.get(node.id);
}

function connectionColor(node: AgentManagerApi.AgentNode) {
  const connection = connectionFor(node);
  if (!connection) return 'default';
  return connection.connected === connection.total ? 'green' : 'orange';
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

/** 连着的 Agent 还没用上所属环境最新的配置。离线的重新连上时会拿到最新配置，不标。 */
function isConfigBehind(node: AgentManagerApi.AgentNode) {
  return (
    ['draining', 'online'].includes(node.status) &&
    Number(node.configRevision) < Number(node.currentConfigRevision)
  );
}

async function loadOptions() {
  const result = await getRuntimeEnvironmentOptionsApi();
  environments.value = result.items;
}

async function loadData() {
  loading.value = true;
  errorMessage.value = '';
  const sortRequest = sorting.start();
  try {
    const nodes = await getAgentNodesApi({
      agentType: applied.value.agentType,
      environmentId: applied.value.environmentId,
      keyword: applied.value.keyword || undefined,
      ...sorting.params,
      page: pagination.current,
      pageSize: pagination.pageSize,
      status: applied.value.status,
    });
    const nodeIds = nodes.items.map((item) => item.id);
    const live =
      canViewConnections.value && nodeIds.length > 0
        ? await getAgentConnectionsApi(nodeIds)
        : { items: [] };
    if (!sortRequest.accept()) return;
    items.value = nodes.items;
    pagination.total = nodes.total;
    connections.value = live.items;
  } catch {
    if (!sortRequest.current()) return;
    errorMessage.value = $t('agent-manager.common.loadFailed');
  } finally {
    if (sortRequest.finish()) loading.value = false;
  }
}

const { sorting, applied, refresh, search } = useListQuery({
  filters: () => filters,
  load: loadData,
  pagination,
  clearSelection: clearBatchSelection,
});

function applyEntry() {
  sorting.reset();
  filters.environmentId =
    typeof route.query.environmentId === 'string' ? route.query.environmentId : undefined;
  filters.agentType = route.query.agentType === 'task' ? 'task' : undefined;
  filters.keyword = '';
  filters.status = undefined;
  return search();
}
watch(
  () => route.fullPath,
  () => {
    if (route.path === '/agent-manager/nodes') void applyEntry();
  },
);
function reset() {
  if (route.query.environmentId || route.query.agentType) {
    return router.replace({ path: route.path });
  }
  return applyEntry();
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
  await applyEntry();
});

useFieldAccess('agent-manager:node');
</script>

<template>
  <BusinessDataView
    :title="$t('agent-manager.nodes.title')"
    :description="$t('agent-manager.nodes.description')"
    resource="agent-manager:node"
    @restored="loadData"
    @open-deleted="clearBatchSelection"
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
          :label="$t('agent-manager.nodes.runStatus')"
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
        :sorting="sorting"
        sort-resource="taskNode"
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
        <template #emptyText>
          <a-empty
            v-if="!loading && !errorMessage"
            :description="
              applied.agentType && !applied.status && !applied.keyword
                ? $t('task-center.configuration.noNodes')
                : undefined
            "
          />
        </template>
        <template #bodyCell="{ column, record }">
          <template v-if="column.dataIndex === 'name'">{{ record.name || '—' }}</template>
          <template v-else-if="column.dataIndex === 'agentType'">
            {{ agentTypeLabel(record.agentType) }}
          </template>
          <template v-else-if="column.dataIndex === 'machineId'">
            <span class="font-mono text-xs" :title="record.machineId">{{ record.machineId }}</span>
          </template>
          <template v-else-if="column.dataIndex === 'agentId'">
            <span class="font-mono text-xs" :title="record.agentId">{{ record.agentId }}</span>
          </template>

          <template
            v-else-if="['hostname', 'ip', 'version', 'os', 'arch'].includes(column.dataIndex)"
          >
            <span dir="ltr">{{ record[column.dataIndex] || '—' }}</span>
          </template>
          <template v-else-if="column.dataIndex === 'labels'">
            <TableCellTags :items="record.labels" empty-text="-" />
          </template>

          <template v-else-if="column.dataIndex === 'connection'">
            <template v-if="canViewConnections">
              <a-tag :color="connectionColor(record)">
                {{
                  connectionFor(record)
                    ? $t('agent-manager.nodes.channelsConnected', {
                        connected: connectionFor(record)?.connected,
                        total: connectionFor(record)?.total,
                      })
                    : $t('agent-manager.nodes.noConnection')
                }}
              </a-tag>
            </template>
            <span v-else>-</span>
          </template>
          <template v-else-if="column.dataIndex === 'runStatus'">
            <a-tag :color="statusColor(record.status)">
              {{ $t(`agent-manager.status.${record.status}`) }}
            </a-tag>
          </template>
          <template v-else-if="column.dataIndex === 'configRevision'">
            {{ record.configRevision }}
            <a-tag v-if="isConfigBehind(record)" class="ms-2" color="orange">
              {{
                $t('agent-manager.nodes.configBehind', { revision: record.currentConfigRevision })
              }}
            </a-tag>
          </template>
          <template v-else-if="column.dataIndex === 'status'">
            <TableStatusSwitch
              v-if="!['pending', 'revoked'].includes(record.status)"
              v-access:code="'agent-manager:node:status'"
              :checked="record.status !== 'disabled'"
              :request="(checked: boolean) => changeStatus(record, checked)"
            />
            <span v-else>-</span>
          </template>
          <template v-else-if="column.dataIndex === 'lastSeenAt'">
            {{ formatDateTime(record.lastSeenAt) || '-' }}
          </template>
          <TableRowActions
            v-else-if="column.key === 'action'"
            :items="[
              {
                key: 'approve',
                label: $t('agent-manager.nodes.approve'),
                access: 'agent-manager:node:approve',
                visible: Boolean(record.status === 'pending'),
                run: () => approve(record),
              },
              {
                key: 'changeDrain',
                label: record.drainRequested
                  ? $t('agent-manager.nodes.resume')
                  : $t('agent-manager.nodes.drain'),
                access: 'agent-manager:node:drain',
                visible: Boolean(!['disabled', 'pending', 'revoked'].includes(record.status)),
                run: () => changeDrain(record, !record.drainRequested),
              },
              {
                key: 'remove',
                label: $t('agent-manager.common.delete'),
                access: 'agent-manager:node:delete',
                danger: true,
                run: () => remove(record),
              },
            ]"
          />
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
                  {{ joinList(connectionFor(record)?.serverNodes ?? []) || '-' }}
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
                row-key="key"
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

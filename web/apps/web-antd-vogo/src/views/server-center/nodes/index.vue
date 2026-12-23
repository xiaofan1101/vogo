<script lang="ts" setup>
import type { VerifyRequest } from '../encryption/options';

import type { ServerCenterApi } from '#/api/server-center';

import { computed, onMounted, ref } from 'vue';

import { useAccess } from '@vben/access';

import { getServerNodesApi, syncServerMasterKeysApi } from '#/api/server-center';
import BusinessDataView from '#/components/business-data-view.vue';
import TableRowActions from '#/components/table-row-actions.vue';
import { $t } from '#/locales';
import { createActionColumn } from '#/utils/action-column';
import { LIST_WIDTH } from '#/utils/list-column-width';

import VerifyDialog from '../encryption/components/verify-dialog.vue';
import { masterKeyRoleText } from '../encryption/options';
import NodeDetailDrawer from './components/node-detail-drawer.vue';
import {
  formatTime,
  gatewayStatus,
  NODE_KEY_STATE_COLORS,
  nodeKeyStateText,
  nodeKeyStatus,
  SERVER_NODE_SYNC_CODE,
  SYNC_STATUS_COLORS,
  t,
} from './options';

/**
 * 「Server中心 → Server节点」：列出 Server 节点，主密钥一列标出每台缺哪些本地主密钥，
 * 「同步」把这台缺的全部补上，「同步到所有缺少的节点」一次补齐每台在线节点。
 * Agent 网关一列标出每台的网关在不在运行、连着几个 Agent。「详情」打开这台节点的抽屉。
 */
defineOptions({ name: 'ServerNodes' });

const { hasAccessByCodes } = useAccess();
const canSync = computed(() => hasAccessByCodes([SERVER_NODE_SYNC_CODE]));

const loading = ref(false);
const data = ref<ServerCenterApi.NodeList>();
const verifyOpen = ref(false);
const verifyRequest = ref<VerifyRequest>();

function openVerify(next: VerifyRequest) {
  verifyRequest.value = next;
  verifyOpen.value = true;
}
const detailOpen = ref(false);
const detailNode = ref<ServerCenterApi.ServerNode>();
const syncResults = ref<ServerCenterApi.SyncResult[]>();

const nodes = computed(() => data.value?.items ?? []);
const anyMissing = computed(() => nodes.value.some((node) => missingCount(node) > 0));

const columns = computed(() => [
  { dataIndex: 'nodeId', key: 'nodeId', title: t('nodeId'), width: 90 },
  { key: 'name', title: t('name'), width: LIST_WIDTH.name },
  { key: 'gateway', title: t('gateway'), width: 190 },
  { dataIndex: 'ip', key: 'ip', title: t('ip'), width: LIST_WIDTH.ip },
  { key: 'version', dataIndex: 'version', title: t('version'), width: 150 },
  { dataIndex: 'commit', title: $t('listColumns.commit'), width: 165 },
  { dataIndex: 'builtAt', title: $t('listColumns.builtAt'), width: LIST_WIDTH.dateTime },
  { key: 'startedAt', title: t('startedAt'), width: LIST_WIDTH.dateTime },
  { key: 'lastRenewAt', title: t('lastRenewAt'), width: LIST_WIDTH.dateTime },
  { key: 'masterKeys', title: t('masterKeys'), width: 200 },
  { key: 'status', title: t('status'), width: LIST_WIDTH.status },
  createActionColumn(canSync.value ? 2 : 1),
]);

async function load() {
  loading.value = true;
  try {
    data.value = await getServerNodesApi();
    // 详情开着时跟着刷新；这台节点已不在列表里就留着原来的信息。
    detailNode.value =
      nodes.value.find((node) => isSameNode(node, detailNode.value)) ?? detailNode.value;
  } finally {
    loading.value = false;
  }
}

// 节点号会被新进程复用，实例标识也相同才是同一台。
function isSameNode(a: ServerCenterApi.ServerNode, b?: ServerCenterApi.ServerNode) {
  return a.nodeId === b?.nodeId && a.instanceId === b.instanceId;
}

function openDetail(node: ServerCenterApi.ServerNode) {
  detailNode.value = node;
  detailOpen.value = true;
}

function keyStatus(node: ServerCenterApi.ServerNode) {
  return data.value ? nodeKeyStatus(node, data.value) : { missing: [], state: 'none' as const };
}

// 离线、还没上报的节点不算缺（状态里 missing 为空），不能同步。
function missingCount(node: ServerCenterApi.ServerNode): number {
  return keyStatus(node).missing.length;
}

function missingText(node: ServerCenterApi.ServerNode): string {
  const keys = keyStatus(node).missing.map(
    (key) => `${key.fingerprint} (${masterKeyRoleText(key.role)})`,
  );
  return t('missingKeys', { keys: keys.join(', ') });
}

function openSync(target?: ServerCenterApi.ServerNode) {
  openVerify({
    notice: t('syncNotice'),
    submit: async (verification) => {
      const result = await syncServerMasterKeysApi({
        all: !target,
        code: verification.code,
        nodeId: target?.nodeId ?? 0,
        password: verification.password,
      });
      syncResults.value = result.results;
      await load();
    },
    title: target
      ? t('syncTitle', { node: `${target.name} #${target.nodeId}` })
      : t('syncAllTitle'),
  });
}

onMounted(load);
</script>

<template>
  <BusinessDataView fill :description="t('description')" :title="t('title')">
    <template #actions>
      <a-space>
        <a-button :loading="loading" data-test="server-nodes-refresh" @click="load">
          {{ t('refresh') }}
        </a-button>
        <a-button
          v-if="canSync"
          data-test="server-nodes-sync-all"
          :disabled="!anyMissing"
          type="primary"
          @click="openSync()"
        >
          {{ t('syncAll') }}
        </a-button>
      </a-space>
    </template>
    <a-table
      main-table
      :loading="loading && !data"
      :columns="columns"
      :data-source="nodes"
      :locale="{ emptyText: t('noNodes') }"
      :pagination="false"
      :row-key="(node: ServerCenterApi.ServerNode) => `${node.nodeId}-${node.instanceId}`"
      :scroll="{ x: 'max-content' }"
      size="small"
    >
      <template #bodyCell="{ column, record }">
        <template v-if="column.key === 'name'">
          <div class="flex min-w-0 items-center gap-2">
            <span class="min-w-0 truncate" :title="record.name">{{ record.name }}</span>
            <a-tag v-if="record.current" class="shrink-0" color="blue">{{
              t('currentNode')
            }}</a-tag>
          </div>
        </template>
        <template v-else-if="column.key === 'version'">{{ record.version || '—' }}</template>
        <template v-else-if="column.dataIndex === 'commit'">
          <span dir="ltr">{{
            record.commit && record.commit !== 'dev' ? record.commit : '—'
          }}</span>
        </template>
        <template v-else-if="column.dataIndex === 'builtAt'">{{
          record.builtAt ? formatTime(record.builtAt) : '—'
        }}</template>
        <template v-else-if="column.key === 'startedAt'">
          {{ formatTime(record.startedAt) }}
        </template>
        <template v-else-if="column.key === 'lastRenewAt'">
          {{ formatTime(record.lastRenewAt) }}
        </template>
        <template v-else-if="column.key === 'status'">
          <a-tag :color="record.online ? 'green' : 'default'">
            {{ record.online ? t('online') : t('offline') }}
          </a-tag>
        </template>
        <template v-else-if="column.key === 'gateway'">
          <span :data-test="`server-node-gateway-${record.nodeId}`">
            <a-tooltip
              v-if="gatewayStatus(record as ServerCenterApi.ServerNode).color"
              :title="gatewayStatus(record as ServerCenterApi.ServerNode).hint"
            >
              <a-tag :color="gatewayStatus(record as ServerCenterApi.ServerNode).color">
                {{ gatewayStatus(record as ServerCenterApi.ServerNode).text }}
              </a-tag>
            </a-tooltip>
            <span v-else class="text-muted-foreground">
              {{ gatewayStatus(record as ServerCenterApi.ServerNode).text }}
            </span>
          </span>
        </template>
        <template v-else-if="column.key === 'masterKeys'">
          <span :data-test="`server-node-keys-${record.nodeId}`">
            <a-tooltip
              v-if="missingCount(record as ServerCenterApi.ServerNode) > 0"
              :title="missingText(record as ServerCenterApi.ServerNode)"
            >
              <a-tag
                :color="
                  NODE_KEY_STATE_COLORS[keyStatus(record as ServerCenterApi.ServerNode).state]
                "
              >
                {{ nodeKeyStateText(keyStatus(record as ServerCenterApi.ServerNode)) }}
              </a-tag>
            </a-tooltip>
            <a-tag
              v-else-if="keyStatus(record as ServerCenterApi.ServerNode).state === 'complete'"
              :color="NODE_KEY_STATE_COLORS.complete"
            >
              {{ nodeKeyStateText(keyStatus(record as ServerCenterApi.ServerNode)) }}
            </a-tag>
            <span v-else class="text-muted-foreground">
              {{ nodeKeyStateText(keyStatus(record as ServerCenterApi.ServerNode)) }}
            </span>
          </span>
        </template>
        <TableRowActions
          v-else-if="column.key === 'action'"
          :items="[
            {
              key: 'openDetail',
              label: $t('operations.common.detail'),
              testId: `server-node-detail-${record.nodeId}`,
              run: () => openDetail(record as ServerCenterApi.ServerNode),
            },
            {
              key: 'openSync',
              label: t('sync'),
              visible: canSync,
              disabled: missingCount(record as ServerCenterApi.ServerNode) === 0,
              testId: `server-node-sync-${record.nodeId}`,
              run: () => openSync(record as ServerCenterApi.ServerNode),
            },
          ]"
        />
      </template>
    </a-table>

    <NodeDetailDrawer v-model:open="detailOpen" :list="data" :node="detailNode" @refresh="load" />
    <VerifyDialog v-model:open="verifyOpen" :request="verifyRequest" />
    <a-modal
      :footer="null"
      :open="Boolean(syncResults)"
      :title="t('syncResultTitle')"
      @cancel="syncResults = undefined"
    >
      <p v-if="syncResults?.length === 0" data-test="server-sync-nothing">{{ t('syncNothing') }}</p>
      <ul v-else class="mb-0 space-y-2 ps-0" data-test="server-sync-results">
        <li
          v-for="result in syncResults"
          :key="`${result.nodeId}-${result.fingerprint}`"
          class="list-none"
        >
          <a-tag :color="SYNC_STATUS_COLORS[result.status]">
            {{ t(`syncStatus.${result.status}`) }}
          </a-tag>
          <span class="font-medium">{{ result.name }}</span>
          <span class="ms-2 font-mono text-sm">{{ result.fingerprint }}</span>
          <div class="text-sm text-muted-foreground">{{ result.message }}</div>
        </li>
      </ul>
    </a-modal>
  </BusinessDataView>
</template>

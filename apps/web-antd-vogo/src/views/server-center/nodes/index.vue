<script lang="ts" setup>
import type { ServerCenterApi } from '#/api/server-center';

import { computed, onMounted, ref } from 'vue';

import { useAccess } from '@vben/access';

import { getServerNodesApi, syncServerMasterKeyApi } from '#/api/server-center';
import BusinessDataView from '#/components/business-data-view.vue';
import VerifyDialog from '#/views/system/config/encryption/components/verify-dialog.vue';

import {
  formatTime,
  isRequired,
  MASTER_KEY_ROLE_COLORS,
  missingNodes,
  SERVER_NODE_SYNC_CODE,
  SYNC_STATUS_COLORS,
  t,
} from './options';

defineOptions({ name: 'ServerNodes' });

const { hasAccessByCodes } = useAccess();
const canSync = computed(() => hasAccessByCodes([SERVER_NODE_SYNC_CODE]));

const loading = ref(false);
const data = ref<ServerCenterApi.NodeList>();
const verifyDialog = ref<InstanceType<typeof VerifyDialog>>();
const syncResults = ref<ServerCenterApi.SyncResult[]>();
const syncedFingerprint = ref('');

const nodes = computed(() => data.value?.items ?? []);
const onlineCount = computed(() => nodes.value.filter((node) => node.online).length);
const usesLocalKey = computed(() => data.value?.masterKeyMode !== 'kms');
const requiredKeys = computed(() =>
  (data.value?.masterKeys ?? []).filter((key) => isRequired(key.role)),
);

const nodeColumns = computed(() => [
  { dataIndex: 'nodeId', key: 'nodeId', title: t('nodeId'), width: 90 },
  { key: 'name', title: t('name'), width: 220 },
  { dataIndex: 'ip', key: 'ip', title: t('ip'), width: 140 },
  { key: 'version', title: t('version'), width: 200 },
  { key: 'startedAt', title: t('startedAt'), width: 170 },
  { key: 'lastRenewAt', title: t('lastRenewAt'), width: 170 },
  { key: 'masterKeys', title: t('masterKeys'), width: 260 },
  { key: 'status', title: t('status'), width: 100 },
]);

const keyColumns = computed(() => [
  { dataIndex: 'fingerprint', key: 'fingerprint', title: t('fingerprint'), width: 180 },
  { key: 'role', title: t('role'), width: 110 },
  { key: 'generatedAt', title: t('generatedAt'), width: 170 },
  { key: 'holders', title: t('holders'), width: 280 },
  { key: 'action', title: t('action'), width: 180 },
]);

async function load() {
  loading.value = true;
  try {
    data.value = await getServerNodesApi();
  } finally {
    loading.value = false;
  }
}

function holdsKey(node: ServerCenterApi.ServerNode, fingerprint: string) {
  return node.masterKeys.includes(fingerprint);
}

function openSync(key: ServerCenterApi.MasterKey) {
  verifyDialog.value?.open({
    notice: t('syncNotice'),
    submit: async (verification) => {
      const result = await syncServerMasterKeyApi({
        code: verification.code,
        fingerprint: key.fingerprint,
        password: verification.password,
      });
      syncedFingerprint.value = key.fingerprint;
      syncResults.value = result.results;
      await load();
    },
    title: t('syncTitle', { fingerprint: key.fingerprint }),
  });
}

onMounted(load);
</script>

<template>
  <BusinessDataView :description="t('description')" :title="t('title')">
    <template #actions>
      <a-button :loading="loading" data-test="server-nodes-refresh" @click="load">
        {{ t('refresh') }}
      </a-button>
    </template>
    <a-spin :spinning="loading && !data">
      <section v-if="data" data-test="server-master-keys">
        <h3 class="mb-1 mt-0 text-base font-semibold">{{ t('masterKeysTitle') }}</h3>
        <p class="mb-3 mt-0 text-sm text-muted-foreground">{{ t('masterKeysDescription') }}</p>
        <a-alert
          v-if="data.masterKeyMode === 'kms'"
          class="mb-4"
          :message="t('kmsMode')"
          show-icon
          type="info"
        />
        <a-alert
          v-else-if="data.masterKeyMode === ''"
          class="mb-4"
          :message="t('notConfigured')"
          show-icon
          type="info"
        />
        <a-table
          v-if="usesLocalKey"
          :columns="keyColumns"
          :data-source="data.masterKeys"
          :locale="{ emptyText: t('noMasterKeys') }"
          :pagination="false"
          row-key="fingerprint"
          :scroll="{ x: 'max-content' }"
          size="small"
        >
          <template #bodyCell="{ column, record }">
            <template v-if="column.key === 'role'">
              <a-tag :color="MASTER_KEY_ROLE_COLORS[record.role as ServerCenterApi.MasterKeyRole]">
                {{ t(`roles.${record.role}`) }}
              </a-tag>
            </template>
            <template v-else-if="column.key === 'generatedAt'">
              {{ formatTime(record.generatedAt) }}
            </template>
            <template v-else-if="column.key === 'holders'">
              <span>
                {{
                  t('holderCount', {
                    held:
                      onlineCount - missingNodes(record as ServerCenterApi.MasterKey, nodes).length,
                    online: onlineCount,
                  })
                }}
              </span>
              <div
                v-if="missingNodes(record as ServerCenterApi.MasterKey, nodes).length > 0"
                :class="isRequired(record.role) ? 'text-red-500' : 'text-muted-foreground'"
                class="text-xs"
                data-test="server-master-key-missing"
              >
                {{
                  t('missingOn', {
                    nodes: missingNodes(record as ServerCenterApi.MasterKey, nodes).join(', '),
                  })
                }}
              </div>
            </template>
            <template v-else-if="column.key === 'action'">
              <a-tooltip v-if="record.role === 'unregistered'" :title="t('unregisteredHint')">
                <a-button disabled size="small" type="link">{{ t('sync') }}</a-button>
              </a-tooltip>
              <a-button
                v-else-if="canSync"
                :data-test="`server-master-key-sync-${record.fingerprint}`"
                :disabled="missingNodes(record as ServerCenterApi.MasterKey, nodes).length === 0"
                size="small"
                type="link"
                @click="openSync(record as ServerCenterApi.MasterKey)"
              >
                {{ t('sync') }}
              </a-button>
            </template>
          </template>
        </a-table>
      </section>

      <section v-if="data" class="mt-6">
        <h3 class="mb-3 mt-0 text-base font-semibold">{{ t('nodesTitle') }}</h3>
        <a-table
          :columns="nodeColumns"
          :data-source="nodes"
          :locale="{ emptyText: t('noNodes') }"
          :pagination="false"
          :row-key="(node: ServerCenterApi.ServerNode) => `${node.nodeId}-${node.instanceId}`"
          :scroll="{ x: 'max-content' }"
          size="small"
        >
          <template #bodyCell="{ column, record }">
            <template v-if="column.key === 'name'">
              <span>{{ record.name }}</span>
              <a-tag v-if="record.current" class="ms-2" color="blue">{{ t('currentNode') }}</a-tag>
            </template>
            <template v-else-if="column.key === 'version'">
              <div>{{ record.version || '—' }}</div>
              <div class="text-xs text-muted-foreground">
                {{ record.commit && record.commit !== 'dev' ? record.commit.slice(0, 12) : '' }}
                {{ record.builtAt ? formatTime(record.builtAt) : '' }}
              </div>
            </template>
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
            <template v-else-if="column.key === 'masterKeys'">
              <span v-if="!usesLocalKey" class="text-muted-foreground">—</span>
              <span v-else-if="!record.masterKeysReportedAt" class="text-muted-foreground">
                {{ t('notReported') }}
              </span>
              <template v-else>
                <a-tag
                  v-for="key in requiredKeys"
                  :key="key.fingerprint"
                  :color="
                    holdsKey(record as ServerCenterApi.ServerNode, key.fingerprint)
                      ? 'green'
                      : record.online
                        ? 'red'
                        : 'default'
                  "
                  class="mb-1 font-mono"
                  :data-test="`server-node-key-${record.nodeId}-${key.fingerprint}`"
                >
                  {{ key.fingerprint }}
                  {{
                    holdsKey(record as ServerCenterApi.ServerNode, key.fingerprint)
                      ? ''
                      : t('missing')
                  }}
                </a-tag>
                <span v-if="requiredKeys.length === 0" class="text-muted-foreground">
                  {{ t('keyCount', { count: record.masterKeys.length }) }}
                </span>
              </template>
            </template>
          </template>
        </a-table>
      </section>
    </a-spin>

    <VerifyDialog ref="verifyDialog" />
    <a-modal
      :footer="null"
      :open="Boolean(syncResults)"
      :title="t('syncResultTitle', { fingerprint: syncedFingerprint })"
      @cancel="syncResults = undefined"
    >
      <p v-if="syncResults?.length === 0" data-test="server-sync-nothing">{{ t('syncNothing') }}</p>
      <ul v-else class="mb-0 space-y-2 ps-0" data-test="server-sync-results">
        <li v-for="result in syncResults" :key="result.nodeId" class="list-none">
          <a-tag :color="SYNC_STATUS_COLORS[result.status]">{{
            t(`syncStatus.${result.status}`)
          }}</a-tag>
          <span class="font-medium">{{ result.name }}</span>
          <span class="ms-2 text-sm text-muted-foreground">{{ result.message }}</span>
        </li>
      </ul>
    </a-modal>
  </BusinessDataView>
</template>

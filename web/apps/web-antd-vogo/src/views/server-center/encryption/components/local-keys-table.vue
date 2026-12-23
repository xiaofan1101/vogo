<script lang="ts" setup>
import type { EncryptionApi } from '#/api/server-center/encryption';

import { computed } from 'vue';
import { useRouter } from 'vue-router';

import { useAccess } from '@vben/access';

import { LIST_WIDTH } from '#/utils/list-column-width';

import {
  formatTime,
  MASTER_KEY_ROLE_COLORS,
  masterKeyRoleText,
  SERVER_NODE_LIST_CODE,
  SERVER_NODES_PATH,
  t,
} from '../options';

/**
 * 本地主密钥列表：每把有几台在线 Server 节点持有、缺在哪几台。只展示，缺的到「Server中心 → Server节点」同步。
 * 当前和历史主密钥缺了标红；后台生成、还没启用的缺了只提示；没登记的不能同步。
 */
defineOptions({ name: 'EncryptionLocalKeysTable' });

const props = defineProps<{ status: EncryptionApi.Status }>();

const router = useRouter();
const { hasAccessByCodes } = useAccess();

const columns = computed(() => [
  { dataIndex: 'fingerprint', key: 'fingerprint', title: t('localKeys.fingerprint'), width: 180 },
  { key: 'role', title: t('localKeys.role'), width: 110 },
  { key: 'generatedAt', title: t('localKeys.generatedAt'), width: LIST_WIDTH.dateTime },
  { key: 'holders', title: t('localKeys.holders'), width: 160 },
  { dataIndex: 'missingNodes', title: t('localKeys.missingNodes'), width: 320 },
]);

const hasMissing = computed(() =>
  props.status.masterKeys.some((key) => key.role !== 'unregistered' && key.missingNodes.length > 0),
);

function isRequired(role: EncryptionApi.LocalKeyHolding['role']): boolean {
  return role === 'current' || role === 'history';
}
</script>

<template>
  <div data-test="encryption-local-keys">
    <a-table
      :columns="columns"
      :data-source="status.masterKeys"
      :locale="{ emptyText: t('localKeys.empty') }"
      :pagination="false"
      row-key="fingerprint"
      :scroll="{ x: 'max-content' }"
      size="small"
    >
      <template #bodyCell="{ column, record }">
        <template v-if="column.key === 'role'">
          <a-tag
            :color="MASTER_KEY_ROLE_COLORS[record.role as EncryptionApi.LocalKeyHolding['role']]"
          >
            {{ masterKeyRoleText(record.role) }}
          </a-tag>
        </template>
        <template v-else-if="column.key === 'generatedAt'">
          {{ formatTime(record.generatedAt) }}
        </template>
        <template v-else-if="column.key === 'holders'">
          {{ t('localKeys.holderCount', { held: record.held, online: status.onlineNodes }) }}
        </template>
        <template v-else-if="column.dataIndex === 'missingNodes'">
          <div
            v-if="record.role === 'unregistered'"
            class="truncate text-muted-foreground"
            data-test="encryption-local-key-unregistered"
          >
            {{ t('localKeys.unregisteredHint') }}
          </div>
          <div
            v-else-if="record.missingNodes.length > 0"
            :class="isRequired(record.role) ? 'text-red-500' : 'text-muted-foreground'"
            class="truncate"
            :title="record.missingNodes.join(', ')"
            data-test="encryption-local-key-missing"
          >
            {{ t('localKeys.missingOn', { nodes: record.missingNodes.join(', ') }) }}
          </div>
          <template v-else>—</template>
        </template>
      </template>
    </a-table>
    <a-button
      v-if="hasMissing && hasAccessByCodes([SERVER_NODE_LIST_CODE])"
      class="mt-2 px-0"
      data-test="encryption-open-server-nodes"
      size="small"
      type="link"
      @click="router.push(SERVER_NODES_PATH)"
    >
      {{ t('localKeys.openServerNodes') }}
    </a-button>
  </div>
</template>

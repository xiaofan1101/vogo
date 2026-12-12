<script lang="ts" setup>
import type { EncryptionApi } from '#/api/system/encryption';

import { computed } from 'vue';
import { useRouter } from 'vue-router';

import { useAccess } from '@vben/access';

import { SERVER_NODE_LIST_CODE, SERVER_NODES_PATH, t } from '../options';

/** 在线 Server 节点的本地主密钥持有汇总；明细和同步在「Server 中心 → 节点管理」。 */
defineOptions({ name: 'EncryptionNodeSummary' });

const props = defineProps<{ status: EncryptionApi.Status }>();

const router = useRouter();
const { hasAccessByCodes } = useAccess();

const usesLocalKey = computed(
  () =>
    props.status.current?.mode === 'local' ||
    props.status.history.some((key) => key.mode === 'local'),
);
const healthy = computed(
  () => props.status.nodes.missingCurrent === 0 && props.status.nodes.missingHistory === 0,
);
</script>

<template>
  <div class="flex flex-wrap items-center gap-2" data-test="encryption-node-summary">
    <span>{{ t('nodesOnline', { count: status.nodes.online }) }}</span>
    <template v-if="usesLocalKey">
      <a-tag v-if="healthy" color="green">{{ t('nodesAllHold') }}</a-tag>
      <template v-else>
        <a-tag v-if="status.nodes.missingCurrent > 0" color="red">
          {{ t('nodesMissingCurrent', { count: status.nodes.missingCurrent }) }}
        </a-tag>
        <a-tag v-if="status.nodes.missingHistory > 0" color="orange">
          {{ t('nodesMissingHistory', { count: status.nodes.missingHistory }) }}
        </a-tag>
      </template>
    </template>
    <a-button
      v-if="hasAccessByCodes([SERVER_NODE_LIST_CODE])"
      data-test="encryption-open-server-center"
      size="small"
      type="link"
      @click="router.push(SERVER_NODES_PATH)"
    >
      {{ t('nodesOpenServerCenter') }}
    </a-button>
  </div>
</template>

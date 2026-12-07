<script lang="ts" setup>
import type { EncryptionApi } from '#/api/system/encryption';

import { computed } from 'vue';

import { joinList } from '#/utils/list-text';

import { describeLocalKeys, formatTime, LOCAL_KEY_ROLE_COLORS, nodeIssues, t } from '../options';

defineOptions({ name: 'EncryptionNodeKeysTable' });

const props = defineProps<{ status: EncryptionApi.Status }>();

// 列宽合计不超过系统配置页的表格区（约 960 像素），默认不横向滚动；拖动列宽由全局表格提供（components/resizable-table）。
const columns = computed(() => [
  { dataIndex: 'node', key: 'node', title: t('node'), width: 220 },
  { dataIndex: 'fingerprints', key: 'fingerprints', title: t('nodeFingerprints'), width: 240 },
  { key: 'check', title: t('nodeCheck'), width: 200 },
  { dataIndex: 'seenAt', key: 'seenAt', title: t('seenAt'), width: 170 },
]);

const issuesByNode = computed(
  () =>
    new Map(
      props.status.nodes.map((node) => [
        node.node,
        nodeIssues(node, props.status.current, props.status.history),
      ]),
    ),
);
// 每个节点持有的指纹标出身份（当前、历史、未使用），排序和「本地主密钥指纹」下拉框一致。
const heldByNode = computed(
  () =>
    new Map(
      props.status.nodes.map((node) => [
        node.node,
        describeLocalKeys(
          node.fingerprints.map((fingerprint) => ({ fingerprint, generatedAt: '' })),
          props.status,
        ),
      ]),
    ),
);
const currentFingerprint = computed(() =>
  props.status.current?.mode === 'local' ? props.status.current.fingerprint : '',
);

function issues(node: string) {
  return issuesByNode.value.get(node) ?? { missingCurrent: false, missingHistory: [] };
}
</script>

<template>
  <a-table
    :columns="columns"
    :data-source="status.nodes"
    :locale="{ emptyText: t('noNodes') }"
    :pagination="false"
    row-key="node"
    size="small"
    table-layout="fixed"
  >
    <template #bodyCell="{ column, record }">
      <template v-if="column.dataIndex === 'node'">
        <span
          :class="{ 'text-destructive': issues(record.node).missingCurrent }"
          data-test="encryption-node-name"
        >
          {{ record.node }}
        </span>
      </template>
      <template v-else-if="column.dataIndex === 'fingerprints'">
        <a-tag
          v-for="key in heldByNode.get(record.node) ?? []"
          :key="key.fingerprint"
          class="mb-1"
          :color="LOCAL_KEY_ROLE_COLORS[key.role]"
          data-test="encryption-node-key"
        >
          <span class="font-mono">{{ key.fingerprint }}</span>
          {{ t(`keyRoles.${key.role}`) }}
        </a-tag>
        <span v-if="record.fingerprints.length === 0" class="text-muted-foreground">
          {{ t('nodeNoKeys') }}
        </span>
      </template>
      <template v-else-if="column.key === 'check'">
        <a-tag
          v-if="issues(record.node).missingCurrent"
          class="mb-1"
          color="error"
          data-test="encryption-node-missing-current"
        >
          {{ t('nodeMissingCurrent', { fingerprint: currentFingerprint }) }}
        </a-tag>
        <a-tag
          v-if="issues(record.node).missingHistory.length > 0"
          class="mb-1"
          color="warning"
          data-test="encryption-node-missing-history"
        >
          {{ t('nodeMissingHistory', { list: joinList(issues(record.node).missingHistory) }) }}
        </a-tag>
        <span
          v-if="
            !issues(record.node).missingCurrent && issues(record.node).missingHistory.length === 0
          "
          class="text-muted-foreground"
        >
          {{ t('nodeOk') }}
        </span>
      </template>
      <template v-else-if="column.dataIndex === 'seenAt'">
        {{ formatTime(record.seenAt) }}
      </template>
    </template>
  </a-table>
</template>

<script lang="ts" setup>
import type { EncryptionApi } from '#/api/system/encryption';

import { computed, ref } from 'vue';

import { joinList } from '#/utils/list-text';

import { formatTime, nodeIssues, t } from '../options';
import { useResizableColumns } from '../resizable-columns';

defineOptions({ name: 'EncryptionNodeKeysTable' });

const props = defineProps<{ status: EncryptionApi.Status }>();

// 列宽可以拖动；默认合计不超过系统配置页的表格区（约 960 像素），拖宽到放不下时表格才横向滚动。
// 最后一列不能拖：它的拖动把手会伸出表格右边，多出一截横向滚动。
const baseColumns = computed(() => [
  { dataIndex: 'node', key: 'node', resizable: true, title: t('node'), width: 220 },
  {
    dataIndex: 'fingerprints',
    key: 'fingerprints',
    resizable: true,
    title: t('nodeFingerprints'),
    width: 240,
  },
  { key: 'check', resizable: true, title: t('nodeCheck'), width: 200 },
  { dataIndex: 'seenAt', key: 'seenAt', title: t('seenAt'), width: 170 },
]);
const container = ref<HTMLElement>();
const { columns, onResize, scrollX } = useResizableColumns(() => baseColumns.value, container);

const issuesByNode = computed(
  () =>
    new Map(
      props.status.nodes.map((node) => [
        node.node,
        nodeIssues(node, props.status.current, props.status.history),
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
  <div ref="container">
    <a-table
      :columns="columns"
      :data-source="status.nodes"
      :locale="{ emptyText: t('noNodes') }"
      :pagination="false"
      row-key="node"
      :scroll="{ x: scrollX }"
      size="small"
      table-layout="fixed"
      @resize-column="onResize"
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
            v-for="fingerprint in record.fingerprints"
            :key="fingerprint"
            class="mb-1 font-mono"
            :color="fingerprint === currentFingerprint ? 'blue' : undefined"
          >
            {{ fingerprint }}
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
  </div>
</template>

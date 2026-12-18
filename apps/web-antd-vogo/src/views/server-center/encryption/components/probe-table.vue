<script lang="ts" setup>
import type { EncryptionApi } from '#/api/server-center/encryption';

import { computed } from 'vue';

import { renderDateTimeCell } from '#/utils/date-time-cell';
import { LIST_WIDTH } from '#/utils/list-column-width';

import { t } from '../options';

defineOptions({ name: 'EncryptionProbeTable' });

defineProps<{ rows: EncryptionApi.NodeProbe[] }>();

const columns = computed(() => [
  { dataIndex: 'name', ellipsis: true, title: t('probe.node'), width: 260 },
  {
    customRender: renderDateTimeCell,
    dataIndex: 'probedAt',
    title: t('probe.time'),
    width: LIST_WIDTH.dateTime,
  },
  { key: 'probeStatus', title: t('probe.result'), width: 360 },
]);

const colors = {
  expired: 'warning',
  fail: 'error',
  ok: 'success',
  pending: 'default',
  unconfigured: 'default',
};

function resultText(row: EncryptionApi.NodeProbe) {
  return row.probeStatus === 'fail'
    ? t('probe.failed', {
        check: t(`probe.checks.${row.probeCheck}`),
        reason: t(`probe.reasons.${row.probeReason}`),
      })
    : t(`probe.${row.probeStatus}`);
}
</script>

<template>
  <a-table
    data-test="encryption-probes"
    :columns="columns"
    :data-source="rows"
    :pagination="false"
    row-key="nodeId"
    :scroll="{ x: 800 }"
    size="small"
    table-layout="fixed"
  >
    <template #bodyCell="{ column, record }">
      <template v-if="column.key === 'probeStatus'">
        <a-tag
          :color="colors[record.probeStatus as EncryptionApi.NodeProbe['probeStatus']]"
          class="max-w-full truncate align-middle"
          :title="resultText(record)"
        >
          {{ resultText(record) }}
        </a-tag>
      </template>
    </template>
  </a-table>
</template>

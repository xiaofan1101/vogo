<script lang="ts" setup>
import type { HostDisk } from './types';

import { computed } from 'vue';

import { formatDateTime } from '@vben/utils';

import { $t } from '#/locales';
import { formatFileSize } from '#/utils/format-file-size';

import { usageColor } from './usage';

/** 所在机器的磁盘分区，Agent 节点和 Server 节点的详情共用。 */
defineOptions({ name: 'HostDisks' });

defineProps<{
  disks: HostDisk[];
  /** 采集时间，还没采到过时为空。 */
  sampledAt?: string;
}>();

const columns = computed(() => [
  { dataIndex: 'mountPoint', title: $t('node-resources.mountPoint'), width: 170 },
  { dataIndex: 'device', title: $t('node-resources.device'), width: 160 },
  { dataIndex: 'fsType', title: $t('node-resources.fsType'), width: 100 },
  { align: 'right' as const, dataIndex: 'used', title: $t('node-resources.used'), width: 110 },
  { align: 'right' as const, dataIndex: 'total', title: $t('node-resources.total'), width: 110 },
  { dataIndex: 'usedPercent', title: $t('node-resources.usedPercent'), width: 190 },
]);
</script>

<template>
  <section data-test="node-disks">
    <div class="mb-3 flex flex-wrap items-baseline justify-between gap-2">
      <h3 class="m-0 text-base font-medium">{{ $t('node-resources.disks') }}</h3>
      <span v-if="sampledAt" class="text-sm text-muted-foreground">
        {{ $t('node-resources.sampledAt') }} {{ formatDateTime(sampledAt) }}
      </span>
    </div>
    <a-table
      :columns="columns"
      :data-source="disks"
      :pagination="false"
      row-key="mountPoint"
      :scroll="{ x: 'max-content' }"
      size="small"
    >
      <template #bodyCell="{ column, record }">
        <span v-if="['mountPoint', 'device', 'fsType'].includes(column.dataIndex)" dir="ltr">
          {{ record[column.dataIndex] || '—' }}
        </span>
        <span v-else-if="['used', 'total'].includes(column.dataIndex)" dir="ltr">
          {{ formatFileSize(Number(record[column.dataIndex])) }}
        </span>
        <!-- 小号进度条只给文字留 32px，放不下「95.8%」，文字另外写。 -->
        <div v-else-if="column.dataIndex === 'usedPercent'" class="flex items-center gap-2">
          <a-progress
            class="!m-0 min-w-0 flex-1"
            :percent="record.usedPercent"
            :show-info="false"
            size="small"
            :stroke-color="usageColor(record.usedPercent)"
          />
          <span class="shrink-0" dir="ltr">{{ record.usedPercent.toFixed(1) }}%</span>
        </div>
      </template>
      <template #emptyText>
        <a-empty :description="$t('node-resources.noDisks')" />
      </template>
    </a-table>
  </section>
</template>

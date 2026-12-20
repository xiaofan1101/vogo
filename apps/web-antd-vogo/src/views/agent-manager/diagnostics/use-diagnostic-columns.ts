import type { ComparisonRow } from './diagnostic-format';

import { computed } from 'vue';

import { formatDateTime } from '@vben/utils';

import { $t } from '#/locales';
import { renderDateTimeCell } from '#/utils/date-time-cell';
import { LIST_WIDTH } from '#/utils/list-column-width';

/** 诊断样本表和节点对比表的列。 */
export function useDiagnosticColumns() {
  const columns = computed(() => [
    {
      fixed: 'left' as const,
      dataIndex: 'agentName',
      title: $t('agent-manager.nodes.name'),
      width: LIST_WIDTH.name,
    },
    { dataIndex: 'agentId', title: $t('agent-manager.nodes.agentId'), width: 220 },
    { dataIndex: 'environmentName', title: $t('agent-manager.common.environment'), width: 190 },
    {
      align: 'right' as const,
      dataIndex: 'cpuPercent',
      title: $t('agent-manager.diagnostics.cpu'),
      width: 110,
    },
    {
      dataIndex: 'memoryBytes',
      align: 'right' as const,
      title: $t('agent-manager.diagnostics.memory'),
      width: 150,
    },
    {
      dataIndex: 'heapBytes',
      align: 'right' as const,
      title: $t('agent-manager.diagnostics.heap'),
      width: 120,
    },
    {
      dataIndex: 'diskFreeBytes',
      align: 'right' as const,
      title: $t('agent-manager.diagnostics.diskFree'),
      width: 150,
    },
    {
      align: 'right' as const,
      dataIndex: 'goroutines',
      title: $t('agent-manager.diagnostics.goroutines'),
      width: 110,
    },
    {
      align: 'right' as const,
      dataIndex: 'gcPauseNs',
      title: $t('agent-manager.diagnostics.gcPause'),
      width: 110,
    },
    {
      align: 'right' as const,
      dataIndex: 'openFds',
      title: $t('agent-manager.diagnostics.openFds'),
      width: 100,
    },
    {
      align: 'right' as const,
      dataIndex: 'runningTasks',
      title: $t('agent-manager.diagnostics.running'),
      width: 140,
    },
    {
      align: 'right' as const,
      dataIndex: 'queueDepth',
      title: $t('agent-manager.diagnostics.queue'),
      width: 130,
    },
    {
      dataIndex: 'spoolBytes',
      align: 'right' as const,
      title: $t('agent-manager.diagnostics.spool'),
      width: 120,
    },
    {
      align: 'right' as const,
      dataIndex: 'outboxItems',
      title: $t('agent-manager.diagnostics.outbox'),
      width: 130,
    },
    {
      align: 'right' as const,
      dataIndex: 'deadLetterItems',
      title: $t('agent-manager.diagnostics.deadLetters'),
      width: 160,
    },
    {
      dataIndex: 'reconnectCount',
      align: 'right' as const,
      title: $t('agent-manager.diagnostics.reconnects'),
      width: 110,
    },
    {
      align: 'right' as const,
      dataIndex: 'websocketRttMs',
      title: $t('agent-manager.diagnostics.rtt'),
      width: 150,
    },
    {
      dataIndex: 'unavailableMetrics',
      title: $t('agent-manager.diagnostics.unavailableMetrics'),
      width: 190,
    },
    {
      dataIndex: 'handlerMetrics',
      title: $t('agent-manager.diagnostics.handlerMetrics'),
      width: 150,
    },
    {
      customRender: renderDateTimeCell,
      dataIndex: 'collectedAt',
      title: $t('agent-manager.diagnostics.collectedAt'),
      width: LIST_WIDTH.dateTime,
    },
  ]);
  const comparisonColumns = computed(() => [
    {
      fixed: 'left' as const,
      dataIndex: 'nodeName',
      title: $t('agent-manager.diagnostics.node'),
      width: 220,
    },
    { dataIndex: 'nodeId', title: $t('listColumns.nodeId'), width: LIST_WIDTH.id },
    { dataIndex: 'environmentName', title: $t('agent-manager.common.environment'), width: 180 },
    {
      align: 'right' as const,
      dataIndex: 'sampleCount',
      title: $t('listColumns.sampleCount'),
      width: 165,
    },
    {
      align: 'right' as const,
      dataIndex: 'total',
      title: $t('listColumns.sampleTotal'),
      width: 150,
    },
    {
      align: 'right' as const,
      dataIndex: 'cpuPercent',
      title: $t('agent-manager.diagnostics.cpu'),
      width: 110,
    },
    {
      dataIndex: 'memoryBytes',
      align: 'right' as const,
      title: $t('agent-manager.diagnostics.memory'),
      width: 140,
    },
    {
      align: 'right' as const,
      dataIndex: 'queueDepth',
      title: $t('agent-manager.diagnostics.queue'),
      width: 110,
    },
    {
      align: 'right' as const,
      dataIndex: 'deadLetterItems',
      title: $t('agent-manager.diagnostics.deadLetters'),
      width: 140,
    },
    {
      dataIndex: 'reconnectCount',
      align: 'right' as const,
      title: $t('agent-manager.diagnostics.reconnects'),
      width: 110,
    },
    {
      align: 'right' as const,
      dataIndex: 'websocketRttMs',
      title: $t('agent-manager.diagnostics.rtt'),
      width: 150,
    },
    {
      // 对比表每行是一个节点，采集时间取该节点最近一条样本。
      customRender: ({ record }: { record: ComparisonRow }) =>
        formatDateTime(record.latest?.collectedAt) || '-',
      dataIndex: 'collectedAt',
      title: $t('agent-manager.diagnostics.collectedAt'),
      width: LIST_WIDTH.dateTime,
    },
    { dataIndex: 'status', title: $t('agent-manager.diagnostics.thresholdStatus'), width: 130 },
  ]);

  return { columns, comparisonColumns };
}

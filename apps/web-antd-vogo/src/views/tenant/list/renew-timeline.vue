<script lang="ts" setup>
import type { TenantApi } from '#/api/tenant/tenant';

import { formatDate, formatDateTime } from '@vben/utils';

import { $t } from '#/locales';
import { labelText } from '#/utils/list-text';

import { recordSpan, renewSpanText } from './renewal';

interface Props {
  records: TenantApi.RenewRecord[];
}

interface Field {
  /** 日期、编号这类机器文字，阿拉伯语下也从左往右显示。 */
  isCode?: boolean;
  label: string;
  value: string;
}

defineOptions({ name: 'TenantRenewTimeline' });

defineProps<Props>();

const ORDER_SOURCE = 'order';
const RENEWED_AT_FORMAT = 'YYYY-MM-DD HH:mm';

function sourceLabel(item: TenantApi.RenewRecord): string {
  return item.source === ORDER_SOURCE
    ? $t('tenant.list.renewSourceOrder')
    : $t('tenant.list.renewSourcePlatform');
}

function expireChange(item: TenantApi.RenewRecord): string {
  const from = item.oldExpireAt ? formatDate(item.oldExpireAt) : $t('tenant.detail.noExpiry');
  return `${from} → ${formatDate(item.newExpireAt)}`;
}

/** 每条记录下面逐项写清楚：到期时间怎么变的、哪张订单、谁操作的、备注；没有的项不写。 */
function fields(item: TenantApi.RenewRecord): Field[] {
  const result: Field[] = [
    { isCode: true, label: $t('tenant.list.expireAt'), value: expireChange(item) },
  ];
  if (item.orderNo) {
    result.push({ isCode: true, label: $t('tenant.commerce.orderNo'), value: item.orderNo });
  }
  if (item.operatorName) {
    result.push({ label: $t('tenant.detail.operator'), value: item.operatorName });
  }
  if (item.remark) {
    result.push({ label: $t('tenant.common.remark'), value: item.remark });
  }
  return result;
}
</script>

<template>
  <a-timeline class="renew-timeline">
    <a-timeline-item
      v-for="(item, index) in records"
      :key="item.id"
      :color="index === 0 ? 'blue' : 'gray'"
    >
      <div class="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1">
        <div class="flex items-center gap-2">
          <span class="font-medium">
            {{ $t('tenant.list.renewSpan', { span: renewSpanText(recordSpan(item)) }) }}
          </span>
          <a-tag :bordered="false" :color="item.source === ORDER_SOURCE ? 'cyan' : 'default'">
            {{ sourceLabel(item) }}
          </a-tag>
        </div>
        <span :title="formatDateTime(item.createdAt)" class="text-xs">
          <span class="text-muted-foreground">{{ labelText($t('tenant.list.renewAt')) }}</span>
          <span dir="ltr">{{ formatDate(item.createdAt, RENEWED_AT_FORMAT) }}</span>
        </span>
      </div>
      <dl class="renew-timeline__fields">
        <template v-for="field in fields(item)" :key="field.label">
          <dt class="text-muted-foreground">{{ labelText(field.label) }}</dt>
          <dd class="break-all">
            <span :dir="field.isCode ? 'ltr' : undefined">{{ field.value }}</span>
          </dd>
        </template>
      </dl>
    </a-timeline-item>
  </a-timeline>
</template>

<style scoped>
/* 字段名一列、值一列，值太长时在自己那一列里换行，不截断。 */
.renew-timeline__fields {
  display: grid;
  grid-template-columns: max-content minmax(0, 1fr);
  gap: 2px 4px;
  margin: 6px 0 0;
  font-size: 12px;
  line-height: 1.6;
}

.renew-timeline__fields dd {
  margin: 0;
}

/* 最后一条下面不留时间线默认的空白。 */
.renew-timeline {
  margin-bottom: 0;
}

.renew-timeline :deep(.ant-timeline-item-last) {
  padding-bottom: 0;
}

.renew-timeline :deep(.ant-timeline-item-last > .ant-timeline-item-content) {
  min-height: 0;
}
</style>

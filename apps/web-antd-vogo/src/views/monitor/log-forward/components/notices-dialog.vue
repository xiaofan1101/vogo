<script lang="ts" setup>
import type { LogForwardApi } from '#/api/monitor/log-forward';

import { computed, ref } from 'vue';

import { getLogForwardNoticesApi } from '#/api/monitor/log-forward';
import { $t } from '#/locales';
import { LIST_WIDTH } from '#/utils/list-column-width';

import { formatForwardTime, noticeKindLabel } from '../options';

defineOptions({ name: 'LogForwardNoticesDialog' });

const t = (key: string) => $t(`operations.logForward.${key}`);

const visible = ref(false);
const loading = ref(false);
const target = ref<LogForwardApi.Target>();
const items = ref<LogForwardApi.NoticeItem[]>([]);
let requestVersion = 0;

const noticeColumns = computed(() => [
  { dataIndex: 'tenantId', title: t('tenant'), width: LIST_WIDTH.id },
  { dataIndex: 'username', title: t('noticeUser'), width: LIST_WIDTH.username },
  { dataIndex: 'kind', title: t('noticeKind'), width: 120 },
  { dataIndex: 'sentAt', title: t('sentAt'), width: LIST_WIDTH.dateTime },
]);

async function load() {
  if (!target.value) return;
  const version = ++requestVersion;
  loading.value = true;
  try {
    const data = await getLogForwardNoticesApi(target.value.id);
    if (version === requestVersion) items.value = data.items;
  } finally {
    if (version === requestVersion) loading.value = false;
  }
}

function openDialog(record: LogForwardApi.Target) {
  target.value = record;
  items.value = [];
  visible.value = true;
  void load();
}

defineExpose({ open: openDialog });
</script>

<template>
  <a-modal
    v-model:open="visible"
    :footer="null"
    :title="target ? `${t('notices')} - ${target.name}` : t('notices')"
    :width="720"
  >
    <p class="mb-3 text-sm text-muted-foreground">{{ t('noticesHint') }}</p>
    <a-table
      :columns="noticeColumns"
      :data-source="items"
      :loading="loading"
      :locale="{ emptyText: t('noticesEmpty') }"
      :pagination="{ pageSize: 10, hideOnSinglePage: true }"
      :row-key="
        (item: LogForwardApi.NoticeItem) =>
          `${item.tenantId}:${item.username}:${item.kind}:${item.sentAt}`
      "
      :scroll="{ x: 'max-content' }"
      size="small"
    >
      <template #bodyCell="{ column, record }">
        <template v-if="column.dataIndex === 'kind'">
          <a-tag :color="record.kind === 'started' ? 'blue' : 'default'">
            {{ noticeKindLabel(record.kind) }}
          </a-tag>
        </template>
        <template v-else-if="column.dataIndex === 'sentAt'">
          {{ formatForwardTime(record.sentAt) }}
        </template>
      </template>
    </a-table>
  </a-modal>
</template>

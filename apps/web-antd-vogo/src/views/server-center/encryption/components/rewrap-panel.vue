<script lang="ts" setup>
import type { EncryptionApi } from '#/api/server-center/encryption';

import { computed, ref } from 'vue';

import { message, Modal } from 'ant-design-vue';

import { startEncryptionRewrapApi } from '#/api/server-center/encryption';
import { $t } from '#/locales';

import { formatTime, t } from '../options';

defineOptions({ name: 'EncryptionRewrapPanel' });

const props = defineProps<{ canManage: boolean; status: EncryptionApi.Status }>();
const emit = defineEmits<{ started: [] }>();

const PERCENT = 100;
const STATE_COLORS: Record<EncryptionApi.RewrapState, string> = {
  failed: 'error',
  finished: 'success',
  running: 'processing',
};

const starting = ref(false);
const rewrap = computed(() => props.status.rewrap);
const running = computed(() => rewrap.value?.state === 'running');
const percent = computed(() => {
  const job = rewrap.value;
  if (!job) return 0;
  if (job.state === 'finished') return PERCENT;
  return job.fields > 0 ? Math.floor((job.done / job.fields) * PERCENT) : 0;
});
/** 各主密钥还剩的密文数，当前主密钥排在前面。 */
const remainingRows = computed(() => {
  const currentRef = props.status.current?.ref ?? '';
  return Object.entries(rewrap.value?.remaining ?? {})
    .map(([ref, count]) => ({ count, isCurrent: ref === currentRef, ref }))
    .toSorted((a, b) => Number(b.isCurrent) - Number(a.isCurrent) || a.ref.localeCompare(b.ref));
});

function start() {
  Modal.confirm({
    content: t('rewrapConfirm'),
    okText: t('rewrapStart'),
    title: $t('operations.common.confirm'),
    async onOk() {
      starting.value = true;
      try {
        await startEncryptionRewrapApi();
        message.success(t('rewrapStarted'));
        emit('started');
      } finally {
        starting.value = false;
      }
    },
  });
}
</script>

<template>
  <section class="mt-6" data-test="encryption-rewrap">
    <div class="mb-3 flex flex-wrap items-center justify-between gap-2">
      <div>
        <h3 class="m-0 text-base font-semibold">{{ t('rewrapTitle') }}</h3>
        <p class="mb-0 mt-1 text-sm text-muted-foreground">{{ t('rewrapDescription') }}</p>
      </div>
      <a-button
        v-if="canManage"
        :disabled="!status.configured || running"
        :loading="starting"
        @click="start"
      >
        {{ t('rewrapStart') }}
      </a-button>
    </div>
    <a-empty v-if="!rewrap" :description="t('rewrapNever')" />
    <template v-else>
      <a-descriptions bordered :column="{ xs: 1, md: 2, xl: 3 }" size="small">
        <a-descriptions-item :label="t('rewrapState')">
          <a-tag :color="STATE_COLORS[rewrap.state]" data-test="encryption-rewrap-state">
            {{ t(`rewrapStates.${rewrap.state}`) }}
          </a-tag>
        </a-descriptions-item>
        <a-descriptions-item :label="t('rewrapStartedAt')">
          {{ formatTime(rewrap.startedAt) }}
        </a-descriptions-item>
        <a-descriptions-item :label="t('rewrapFinishedAt')">
          {{ formatTime(rewrap.finishedAt) }}
        </a-descriptions-item>
        <a-descriptions-item :label="t('rewrapStartedBy')">
          {{ rewrap.startedBy || '—' }}
        </a-descriptions-item>
        <a-descriptions-item :label="t('rewrapProgress')" :span="2">
          <a-progress
            :percent="percent"
            size="small"
            :status="rewrap.state === 'failed' ? 'exception' : undefined"
          />
          <span data-test="encryption-rewrap-progress">
            {{
              t('rewrapProgressText', {
                done: rewrap.done,
                failed: rewrap.failed,
                fields: rewrap.fields,
                rewrapped: rewrap.rewrapped,
                rows: rewrap.rows,
              })
            }}
          </span>
        </a-descriptions-item>
        <a-descriptions-item v-if="rewrap.lastError" :label="t('rewrapLastError')" :span="3">
          <span class="break-all text-destructive" data-test="encryption-rewrap-error">
            {{ rewrap.lastError }}
          </span>
        </a-descriptions-item>
      </a-descriptions>
      <h4 class="mb-2 mt-4 text-sm font-semibold">{{ t('remainingTitle') }}</h4>
      <a-empty v-if="remainingRows.length === 0" :description="t('remainingEmpty')" />
      <ul v-else class="m-0 list-none p-0" data-test="encryption-rewrap-remaining">
        <li
          v-for="row in remainingRows"
          :key="row.ref"
          class="flex flex-wrap items-center gap-2 border-b py-2 last:border-b-0"
        >
          <span class="break-all font-mono text-xs">{{ row.ref }}</span>
          <a-tag v-if="row.isCurrent" color="blue">{{ t('currentKey') }}</a-tag>
          <span class="ms-auto">{{ t('remainingCount', { count: row.count }) }}</span>
        </li>
      </ul>
    </template>
  </section>
</template>

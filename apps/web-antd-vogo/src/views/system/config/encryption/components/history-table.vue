<script lang="ts" setup>
import type { EncryptionApi } from '#/api/system/encryption';

import { computed, ref } from 'vue';

import { message } from 'ant-design-vue';

import { removeEncryptionHistoryApi } from '#/api/system/encryption';
import { $t } from '#/locales';

import { formatTime, historyRemaining, masterKeySummary, t } from '../options';
import { useResizableColumns } from '../resizable-columns';
import VerifyDialog from './verify-dialog.vue';

defineOptions({ name: 'EncryptionHistoryTable' });

const props = defineProps<{ canManage: boolean; status: EncryptionApi.Status }>();
const emit = defineEmits<{ removed: [] }>();

const verifyDialog = ref<InstanceType<typeof VerifyDialog>>();

// 前三列可以拖动；默认合计不超过系统配置页的表格区（约 960 像素），拖宽到放不下时表格才横向滚动。
// 「剩余密文」不能拖：没有删除权限时它是最后一列，拖动把手会伸出表格右边，多出一截横向滚动。
const baseColumns = computed(() => [
  { dataIndex: 'ref', key: 'ref', resizable: true, title: t('masterKey'), width: 300 },
  { dataIndex: 'addedAt', key: 'addedAt', resizable: true, title: t('addedAt'), width: 170 },
  { dataIndex: 'retiredAt', key: 'retiredAt', resizable: true, title: t('retiredAt'), width: 170 },
  { key: 'remaining', title: t('remaining'), width: 160 },
  ...(props.canManage
    ? [
        {
          fixed: 'right' as const,
          key: 'action',
          title: $t('operations.common.actions'),
          width: 90,
        },
      ]
    : []),
]);
const container = ref<HTMLElement>();
const { columns, onResize, scrollX } = useResizableColumns(() => baseColumns.value, container);

/** 每把历史主密钥「还剩多少密文」一栏显示的文字：主文字和补充说明（统计不完整、统计早于换下时间）。 */
const remainingByRef = computed(
  () =>
    new Map(
      props.status.history.map((key) => {
        const { count, state } = historyRemaining(key, props.status.rewrap);
        const counted = state !== 'notCounted' && state !== 'running';
        return [
          key.ref,
          {
            main: counted ? t('remainingCount', { count }) : t(`remainingStates.${state}`),
            muted: !counted,
            note: counted && state !== 'counted' ? t(`remainingStates.${state}`) : '',
          },
        ];
      }),
    ),
);

function remove(key: EncryptionApi.MasterKey) {
  verifyDialog.value?.open({
    danger: true,
    notice: t('removeHistoryNotice', { key: masterKeySummary(key) }),
    submit: async (verification) => {
      await removeEncryptionHistoryApi({
        code: verification.code,
        password: verification.password,
        ref: key.ref,
      });
      message.success($t('operations.common.operationSuccess'));
      emit('removed');
    },
    title: t('removeHistoryTitle'),
  });
}
</script>

<template>
  <div ref="container">
    <a-table
      :columns="columns"
      :data-source="status.history"
      :locale="{ emptyText: t('noHistory') }"
      :pagination="false"
      row-key="ref"
      :scroll="{ x: scrollX }"
      size="small"
      table-layout="fixed"
      @resize-column="onResize"
    >
      <template #bodyCell="{ column, record }">
        <template v-if="column.dataIndex === 'ref'">
          <div>{{ masterKeySummary(record as EncryptionApi.MasterKey) }}</div>
          <div class="break-all font-mono text-xs text-muted-foreground">{{ record.ref }}</div>
        </template>
        <template v-else-if="column.dataIndex === 'addedAt'">
          {{ formatTime(record.addedAt) }}
        </template>
        <template v-else-if="column.dataIndex === 'retiredAt'">
          {{ formatTime(record.retiredAt) }}
        </template>
        <template v-else-if="column.key === 'remaining'">
          <div data-test="encryption-history-remaining">
            <span :class="{ 'text-muted-foreground': remainingByRef.get(record.ref)?.muted }">
              {{ remainingByRef.get(record.ref)?.main }}
            </span>
            <div v-if="remainingByRef.get(record.ref)?.note" class="text-xs text-muted-foreground">
              {{ remainingByRef.get(record.ref)?.note }}
            </div>
          </div>
        </template>
        <template v-else-if="column.key === 'action'">
          <a-button
            danger
            size="small"
            type="link"
            @click="remove(record as EncryptionApi.MasterKey)"
          >
            {{ $t('operations.common.delete') }}
          </a-button>
        </template>
      </template>
    </a-table>
    <VerifyDialog ref="verifyDialog" />
  </div>
</template>

<script lang="ts" setup>
import type { VerifyRequest } from '../options';

import type { EncryptionApi } from '#/api/server-center/encryption';

import { computed, ref } from 'vue';

import { message } from 'ant-design-vue';

import { removeEncryptionHistoryApi } from '#/api/server-center/encryption';
import TableRowActions from '#/components/table-row-actions.vue';
import { $t } from '#/locales';
import { createActionColumn } from '#/utils/action-column';
import { LIST_WIDTH } from '#/utils/list-column-width';

import { formatTime, historyRemaining, masterKeySummary, providerLabel, t } from '../options';
import VerifyDialog from './verify-dialog.vue';

defineOptions({ name: 'EncryptionHistoryTable' });

const props = defineProps<{ canManage: boolean; status: EncryptionApi.Status }>();
const emit = defineEmits<{ removed: [] }>();

const verifyOpen = ref(false);
const verifyRequest = ref<VerifyRequest>();

function openVerify(next: VerifyRequest) {
  verifyRequest.value = next;
  verifyOpen.value = true;
}

// 引用、模式、服务商、区域、密钥 ID 和指纹各占一列，合计宽于系统配置页的表格区（约 960 像素），在表格内横向滚动；
// 拖动列宽由全局表格提供（components/resizable-table）。
const columns = computed(() => [
  { dataIndex: 'ref', title: $t('listColumns.keyReference'), width: 240 },
  { dataIndex: 'mode', title: t('mode'), width: 150 },
  { dataIndex: 'provider', title: t('provider'), width: 160 },
  { dataIndex: 'region', title: t('region'), width: 200 },
  { dataIndex: 'keyId', title: t('keyId'), width: 240 },
  { dataIndex: 'fingerprint', title: t('fingerprint'), width: 190 },
  { dataIndex: 'addedAt', key: 'addedAt', title: t('addedAt'), width: LIST_WIDTH.dateTime },
  { dataIndex: 'retiredAt', key: 'retiredAt', title: t('retiredAt'), width: LIST_WIDTH.dateTime },
  { key: 'remaining', title: t('remaining'), width: 160 },
  ...(props.canManage ? [createActionColumn(1)] : []),
]);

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
  openVerify({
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
  <div>
    <a-table
      :columns="columns"
      :data-source="status.history"
      :locale="{ emptyText: t('noHistory') }"
      :pagination="false"
      row-key="ref"
      :scroll="{ x: 'max-content' }"
      size="small"
      table-layout="fixed"
    >
      <template #bodyCell="{ column, record }">
        <template v-if="column.dataIndex === 'mode'">
          {{ t(record.mode === 'local' ? 'modes.local' : 'modes.kms') }}
        </template>
        <template v-else-if="column.dataIndex === 'provider'">
          {{ record.mode === 'local' ? '—' : providerLabel(record.provider) }}
        </template>
        <template v-else-if="column.dataIndex === 'region' || column.dataIndex === 'keyId'">
          {{ record.mode === 'local' ? '—' : record[column.dataIndex] || '—' }}
        </template>
        <template v-else-if="column.dataIndex === 'fingerprint'">
          {{ record.mode === 'local' ? record.fingerprint || '—' : '—' }}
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
        <TableRowActions
          v-else-if="column.key === 'action'"
          :items="[
            {
              key: 'remove',
              label: $t('operations.common.delete'),
              danger: true,
              run: () => remove(record as EncryptionApi.MasterKey),
            },
          ]"
        />
      </template>
    </a-table>
    <VerifyDialog v-model:open="verifyOpen" :request="verifyRequest" />
  </div>
</template>

<script lang="ts" setup>
import type { Dayjs } from 'dayjs';

import type { LogForwardApi } from '#/api/monitor/log-forward';

import { computed, ref } from 'vue';

import { message } from 'ant-design-vue';

import { resendLogForwardApi } from '#/api/monitor/log-forward';
import { $t } from '#/locales';
import { createDatePickerPresets } from '#/utils/date-picker-presets';
import { interfaceNow } from '#/utils/interface-time';

import { logTypeLabel } from '../options';

defineOptions({ name: 'LogForwardResendDialog' });

/** 默认从一小时前开始重新发送。 */
const DEFAULT_LOOKBACK_HOURS = 1;

const t = (key: string) => $t(`operations.logForward.${key}`);

const visible = ref(false);
const submitting = ref(false);
const target = ref<LogForwardApi.Target>();
const from = ref<Dayjs>();
const logTypes = ref<LogForwardApi.LogType[]>([]);

const logTypeOptions = computed(() =>
  (target.value?.logTypes ?? []).map((type) => ({ label: logTypeLabel(type), value: type })),
);

// 开始时间不能晚于现在，预设也只保留不晚于现在的选项。
const pastPresets = computed(() => {
  const now = interfaceNow();
  return createDatePickerPresets(now, $t).filter((preset) => !preset.value.isAfter(now));
});

function isFutureDay(current: Dayjs) {
  return current.isAfter(interfaceNow(), 'day');
}

function openDialog(record: LogForwardApi.Target) {
  target.value = record;
  from.value = interfaceNow().subtract(DEFAULT_LOOKBACK_HOURS, 'hour').startOf('minute');
  logTypes.value = [];
  visible.value = true;
}

async function submit() {
  if (!target.value) return;
  if (!from.value) {
    message.warning(t('resendFromRequired'));
    return;
  }
  if (from.value.isAfter(interfaceNow())) {
    message.warning(t('resendFromFuture'));
    return;
  }
  submitting.value = true;
  try {
    // 按浏览器时区换算成带时区偏移的 RFC3339 时间。
    await resendLogForwardApi({
      from: from.value.format(),
      id: target.value.id,
      logTypes: [...logTypes.value],
    });
    message.success(t('resendSuccess'));
    visible.value = false;
  } finally {
    submitting.value = false;
  }
}

defineExpose({ open: openDialog });
</script>

<template>
  <a-modal
    v-model:open="visible"
    :confirm-loading="submitting"
    :title="t('resendTitle')"
    :width="560"
    @ok="submit"
  >
    <a-alert class="mb-4" :message="t('resendHint')" show-icon type="warning" />
    <a-form :label-col="{ span: 6 }" :wrapper-col="{ span: 17 }">
      <a-form-item :label="t('resendFrom')" required>
        <a-date-picker
          v-model:value="from"
          class="w-full"
          data-test="log-forward-resend-from"
          :disabled-date="isFutureDay"
          format="YYYY-MM-DD HH:mm:ss"
          :presets="pastPresets"
          show-time
        />
      </a-form-item>
      <a-form-item :extra="t('resendLogTypesHint')" :label="t('logTypesLabel')">
        <a-select
          v-model:value="logTypes"
          allow-clear
          mode="multiple"
          :options="logTypeOptions"
          :placeholder="t('allTargetLogTypes')"
        />
      </a-form-item>
    </a-form>
  </a-modal>
</template>

<script lang="ts" setup>
import type { Dayjs } from 'dayjs';

import type { LogForwardApi } from '#/api/monitor/log-forward';

import { computed, ref, watch } from 'vue';

import { message } from 'ant-design-vue';

import { resendLogForwardApi } from '#/api/monitor/log-forward';
import { $t } from '#/locales';
import { createDatePickerPresets } from '#/utils/date-picker-presets';
import { interfaceNow, parseInterfaceTime } from '#/utils/interface-time';

import { logTypeLabel } from '../options';

defineOptions({ name: 'LogForwardResendDialog' });

const props = defineProps<{ target?: LogForwardApi.Target }>();

/** 默认从一小时前开始重新发送。 */
const DEFAULT_LOOKBACK_HOURS = 1;

const t = (key: string) => $t(`operations.logForward.${key}`);

const visible = defineModel<boolean>('open', { default: false });
const submitting = ref(false);
const from = ref<Dayjs>();
const logTypes = ref<LogForwardApi.LogType[]>([]);

const logTypeOptions = computed(() =>
  (props.target?.logTypes ?? []).map((type) => ({ label: logTypeLabel(type), value: type })),
);

// 开始时间不能晚于现在，预设也只保留不晚于现在的选项。
const pastPresets = computed(() => {
  const now = interfaceNow();
  return createDatePickerPresets(now, $t).filter((preset) => !preset.value.isAfter(now));
});

function isFutureDay(current: Dayjs) {
  return current.isAfter(interfaceNow(), 'day');
}

watch(visible, (value) => {
  if (!value) return;
  from.value = interfaceNow().subtract(DEFAULT_LOOKBACK_HOURS, 'hour').startOf('minute');
  logTypes.value = [];
});

async function submit() {
  if (!props.target) return;
  if (!from.value) {
    message.warning(t('resendFromRequired'));
    return;
  }
  // 选择器给出的是界面上看到的钟点：按界面时区（偏好设置里的时区）理解，再换成带偏移的 RFC3339。
  // 直接用选择器的值会按浏览器时区算，两者不同时重新发送的起点会差一个时区差。
  const start = parseInterfaceTime(from.value.format('YYYY-MM-DD HH:mm:ss'));
  if (start.isAfter(interfaceNow())) {
    message.warning(t('resendFromFuture'));
    return;
  }
  submitting.value = true;
  try {
    await resendLogForwardApi({
      from: start.format(),
      id: props.target.id,
      logTypes: [...logTypes.value],
    });
    message.success(t('resendSuccess'));
    visible.value = false;
  } finally {
    submitting.value = false;
  }
}
</script>

<template>
  <a-modal
    centered
    v-model:open="visible"
    :confirm-loading="submitting"
    :title="t('resendTitle')"
    :width="560"
    @ok="submit"
  >
    <a-alert class="mb-4" :message="t('resendHint')" show-icon type="warning" />
    <a-form layout="vertical">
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
          option-filter-prop="label"
          :options="logTypeOptions"
          :placeholder="t('allTargetLogTypes')"
        />
      </a-form-item>
    </a-form>
  </a-modal>
</template>

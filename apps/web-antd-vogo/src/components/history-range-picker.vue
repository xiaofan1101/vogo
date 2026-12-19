<script lang="ts" setup>
import type { Dayjs } from 'dayjs';

import { computed, ref } from 'vue';

import { Button, DatePicker } from 'ant-design-vue';
import dayjs from 'dayjs';

import { $t } from '#/locales';
import { createHistoryDateRangePresets } from '#/utils/date-picker-presets';
import { interfaceNow, parseInterfaceTime } from '#/utils/interface-time';

defineOptions({ name: 'HistoryRangePicker', inheritAttrs: false });
const props = withDefaults(defineProps<{ showTime?: boolean; valueFormat?: string }>(), {
  showTime: true,
  valueFormat: 'YYYY-MM-DD HH:mm:ss',
});
const value = defineModel<[string, string] | undefined>('value');
const { RangePicker } = DatePicker;
const open = ref(false);
// 值是界面上看到的钟点（不带偏移），「今天」和读回的值都按界面时区。
const anchor = ref(interfaceNow());
// Hand-picked dates cover whole days: the start at midnight, the end at its final second.
const timeOptions = computed(
  () =>
    props.showTime && {
      format: 'HH:mm:ss',
      defaultValue: [anchor.value.startOf('day'), anchor.value.endOf('day')],
    },
);
const presets = computed(() => createHistoryDateRangePresets(anchor.value));
const pickerValue = computed<[Dayjs, Dayjs] | undefined>(() =>
  value.value
    ? [parseInterfaceTime(value.value[0]), parseInterfaceTime(value.value[1])]
    : undefined,
);
const draft = ref<[Dayjs | null, Dayjs | null] | null>(null);
const canConfirm = computed(() => {
  const [from, to] = draft.value || [];
  return from?.isValid() && to?.isValid() && !from.isAfter(to);
});

function onOpenChange(nextOpen: boolean) {
  open.value = nextOpen;
  if (nextOpen) {
    // Refresh relative dates when reopening a tab kept alive overnight.
    anchor.value = interfaceNow();
    draft.value = pickerValue.value || null;
  }
}

function apply(range: [Dayjs | string, Dayjs | string] | null) {
  value.value = range
    ? [dayjs(range[0]).format(props.valueFormat), dayjs(range[1]).format(props.valueFormat)]
    : undefined;
  open.value = false;
}

function onCalendarChange(range: [Dayjs | null | string, Dayjs | null | string] | null) {
  draft.value = range
    ? [range[0] ? dayjs(range[0]) : null, range[1] ? dayjs(range[1]) : null]
    : null;
}

function confirm() {
  if (canConfirm.value && draft.value?.[0] && draft.value[1]) {
    apply([draft.value[0], draft.value[1]]);
  }
}
</script>

<template>
  <RangePicker
    :placeholder="
      showTime
        ? [$t('core.datePicker.startDateTime'), $t('core.datePicker.endDateTime')]
        : [$t('core.datePicker.startDate'), $t('core.datePicker.endDate')]
    "
    v-bind="$attrs"
    :value="pickerValue"
    :open="open"
    :show-time="timeOptions"
    :format="showTime ? 'YYYY-MM-DD HH:mm:ss' : 'YYYY-MM-DD'"
    :popup-class-name="
      showTime
        ? 'history-range-picker-popup history-range-picker-with-time'
        : 'history-range-picker-popup'
    "
    @change="apply"
    @calendar-change="onCalendarChange"
    @open-change="onOpenChange"
  >
    <template #renderExtraFooter>
      <div class="history-range-picker-footer">
        <div class="history-range-picker-shortcuts">
          <Button
            v-for="preset in presets"
            :key="preset.label"
            size="small"
            @click="apply(preset.value)"
          >
            {{ preset.label }}
          </Button>
        </div>
        <div class="history-range-picker-actions">
          <Button size="small" @click="apply(null)">{{ $t('core.datePicker.clearRange') }}</Button>
          <Button
            v-if="!showTime"
            size="small"
            type="primary"
            :disabled="!canConfirm"
            @click="confirm"
          >
            {{ $t('core.datePicker.confirmRange') }}
          </Button>
        </div>
      </div>
    </template>
  </RangePicker>
</template>

<style>
/* 日期弹层挂在 body 上，scoped 样式管不到；选择器只用本组件给弹层加的类名限定。 */
.history-range-picker-popup .ant-picker-footer-extra {
  padding: 8px 12px;
  line-height: normal;
}

/* Keep the native time confirmation so typed and calendar values both submit. */
.history-range-picker-with-time .ant-picker-footer {
  display: grid;
  grid-template-columns: 1fr auto;
  gap: 4px;
  align-items: center;
  padding: 8px 12px;
}

.history-range-picker-with-time .ant-picker-footer-extra,
.history-range-picker-with-time .history-range-picker-footer {
  display: contents;
}

.history-range-picker-with-time .history-range-picker-shortcuts {
  grid-column: 1 / -1;
}

.history-range-picker-with-time .history-range-picker-actions {
  grid-row: 2;
  grid-column: 1;
}

.history-range-picker-with-time .ant-picker-ranges {
  grid-row: 2;
  grid-column: 2;
  padding: 0;
  margin: 0;
  line-height: normal;
}

.history-range-picker-footer,
.history-range-picker-shortcuts,
.history-range-picker-actions {
  display: flex;
  gap: 4px;
  align-items: center;
}

.history-range-picker-footer .ant-btn-sm {
  padding-inline: 4px;
}

.history-range-picker-footer,
.history-range-picker-shortcuts {
  flex-wrap: wrap;
}

.history-range-picker-actions {
  margin-inline-start: auto;
}
</style>

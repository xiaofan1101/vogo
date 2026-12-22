<script lang="ts" setup>
import type { UserApi } from '#/api/system/user';

import { computed, ref, watch } from 'vue';

import { message } from 'ant-design-vue';

import { lockUserApi } from '#/api/system/user';
import { useModalSubmit } from '#/composables/use-modal-submit';
import { $t } from '#/locales';
import { createDatePickerPresets } from '#/utils/date-picker-presets';
import { interfaceNow, parseInterfaceTime } from '#/utils/interface-time';

defineOptions({ name: 'UserLockDialog' });

const props = defineProps<{ record?: UserApi.Item }>();
const emit = defineEmits<{ success: [] }>();
const open = defineModel<boolean>('open', { default: false });

/** 默认锁定 30 分钟，与登录失败锁定的默认时长一致。 */
const DEFAULT_LOCK_MINUTES = 30;

const datePickerPresets = computed(() => createDatePickerPresets());
const { modalProps, submit, submitting } = useModalSubmit(
  open,
  handleLockSubmit,
  () => props.record?.id,
);
const lockUntil = ref('');

watch(open, (value) => {
  if (!value) return;
  // 带时区偏移发送，后端按偏移换算，不受服务器时区影响。
  lockUntil.value = interfaceNow()
    .add(DEFAULT_LOCK_MINUTES, 'minute')
    .format('YYYY-MM-DDTHH:mm:ssZ');
});

async function handleLockSubmit(close: () => void) {
  if (
    !props.record ||
    !lockUntil.value ||
    !parseInterfaceTime(lockUntil.value).isAfter(interfaceNow())
  ) {
    message.warning($t('system.texts.lockUntilMustBeFuture'));
    return;
  }
  await lockUserApi(props.record.id, lockUntil.value);
  message.success($t('system.texts.accountLocked'));
  close();
  emit('success');
}
</script>

<template>
  <a-modal
    centered
    v-model:open="open"
    v-bind="modalProps"
    :title="$t('system.texts.lockAccountArg0', { arg0: record?.username || '' })"
    @ok="submit"
  >
    <a-form :disabled="submitting" layout="vertical">
      <a-form-item :label="$t('system.texts.lockUntil')" required>
        <a-date-picker
          v-model:value="lockUntil"
          :presets="datePickerPresets"
          class="w-full"
          show-time
          value-format="YYYY-MM-DDTHH:mm:ssZ"
        />
      </a-form-item>
    </a-form>
  </a-modal>
</template>

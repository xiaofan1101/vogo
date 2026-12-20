<script setup lang="ts">
import { IconifyIcon } from '@vben/icons';

import { antdDirection } from '#/adapter/antd-config';
import { $t } from '#/locales';

const props = withDefaults(
  defineProps<{
    confirmLoading?: boolean;
    icon?: string;
    maskClosable?: boolean;
    okDisabled?: boolean;
    okText?: string;
    title: string;
    width?: string;
  }>(),
  {
    icon: 'lucide:square-pen',
    maskClosable: true,
    okText: undefined,
    width: 'min(100vw, clamp(760px, 58vw, 872px))',
  },
);
const emit = defineEmits<{ afterClose: []; cancel: []; ok: [] }>();
const open = defineModel<boolean>('open', { required: true });

function cancel() {
  if (props.confirmLoading) return;
  open.value = false;
  emit('cancel');
}

function afterOpenChange(shown: boolean) {
  if (!shown) emit('afterClose');
}
</script>

<template>
  <a-config-provider
    :direction="antdDirection"
    :theme="{ token: { controlHeight: 36, fontSize: 15 } }"
  >
    <a-drawer
      :open="open"
      role="dialog"
      aria-modal="true"
      :aria-label="title"
      :closable="false"
      :keyboard="!confirmLoading"
      :mask-closable="maskClosable && !confirmLoading"
      :width="width"
      :header-style="{ padding: '18px clamp(16px, 2.3vw, 34px)' }"
      :body-style="{ padding: '22px clamp(16px, 2.3vw, 34px)' }"
      :footer-style="{ padding: '15px clamp(16px, 2.3vw, 34px)' }"
      placement="right"
      destroy-on-close
      @close="cancel"
      @after-open-change="afterOpenChange"
    >
      <template #title>
        <div class="flex items-center gap-3 text-[22px] font-semibold leading-7">
          <IconifyIcon :icon="icon" class="text-primary size-7 shrink-0" aria-hidden="true" />
          {{ title }}
        </div>
      </template>
      <template #extra>
        <a-button
          type="text"
          :aria-label="$t('system.texts.close')"
          :disabled="confirmLoading"
          @click="cancel"
        >
          <template #icon><IconifyIcon icon="lucide:x" class="size-6" /></template>
        </a-button>
      </template>

      <slot></slot>

      <template #footer>
        <div class="flex flex-wrap items-center justify-end gap-3">
          <a-button class="min-w-20" :disabled="confirmLoading" @click="cancel">
            {{ $t('common.cancel') }}
          </a-button>
          <a-button
            class="min-w-24"
            type="primary"
            :loading="confirmLoading"
            :disabled="okDisabled || confirmLoading"
            @click="emit('ok')"
          >
            {{ okText || $t('system.texts.save') }}
          </a-button>
        </div>
      </template>
    </a-drawer>
  </a-config-provider>
</template>

<script setup lang="ts">
import type { DeletedDataApi } from '#/api/system/deleted-data';

import { IconifyIcon } from '@vben/icons';

import { $t } from '#/locales';

defineProps<{
  busy: boolean;
  minListHeight: number;
  mode: DeletedDataApi.ViewMode;
  open: boolean;
  title: string;
}>();
const emit = defineEmits<{ close: []; closed: [] }>();
</script>

<template>
  <div v-if="mode === 'inline'" class="business-data-view__body px-5 pb-5 pt-4">
    <slot></slot>
  </div>
  <a-drawer
    v-else
    :open="open"
    role="dialog"
    aria-modal="true"
    :aria-label="$t('deleted-data.open')"
    :placement="mode"
    width="min(100vw, max(860px, 72vw))"
    height="min(92dvh, max(560px, 70dvh))"
    :closable="false"
    :keyboard="!busy"
    :mask-closable="!busy"
    :header-style="{ padding: '16px 20px' }"
    :body-style="{ padding: '16px 20px 20px' }"
    destroy-on-close
    @close="emit('close')"
    @after-open-change="(shown: boolean) => !shown && emit('closed')"
  >
    <template #title>
      <div class="flex flex-wrap items-center gap-3">
        <span class="inline-flex items-center gap-2 text-lg font-semibold">
          <IconifyIcon icon="lucide:trash-2" class="size-5 text-primary" aria-hidden="true" />
          {{ $t('deleted-data.open') }}
        </span>
        <span v-if="title" class="border-s ps-3 text-sm font-normal text-muted-foreground">
          {{ title }}
        </span>
      </div>
    </template>
    <template #extra>
      <a-button
        type="text"
        :aria-label="mode === 'bottom' ? $t('common.collapse') : $t('system.texts.close')"
        :disabled="busy"
        @click="emit('close')"
      >
        <template #icon>
          <IconifyIcon
            :icon="mode === 'bottom' ? 'lucide:chevron-down' : 'lucide:x'"
            class="size-5"
          />
        </template>
        <template v-if="mode === 'bottom'">{{ $t('common.collapse') }}</template>
      </a-button>
    </template>
    <!-- 桌面沿用主表的表体滚动和固定表头，窄屏由抽屉正文整体滚动。 -->
    <div
      class="business-data-view__body business-data-view--scroll flex min-h-full flex-col"
      :style="{ '--list-min-height': `${minListHeight}px` }"
    >
      <slot></slot>
    </div>
  </a-drawer>
</template>

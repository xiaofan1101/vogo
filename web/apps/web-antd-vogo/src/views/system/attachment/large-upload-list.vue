<script lang="ts" setup>
import type { LargeUploadItem } from './large-uploads';

import { $t } from '#/locales';

defineOptions({ name: 'LargeUploadList' });

defineProps<{ items: LargeUploadItem[] }>();

const emit = defineEmits<{
  cancel: [key: string];
  remove: [key: string];
  resume: [key: string];
}>();

function percent(item: LargeUploadItem) {
  if (item.phase === 'merging' || item.phase === 'done') return 100;
  return item.size > 0 ? Math.floor((item.uploadedBytes * 100) / item.size) : 0;
}

function progressStatus(item: LargeUploadItem) {
  if (item.phase === 'failed') return 'exception';
  if (item.phase === 'done') return 'success';
  if (item.phase === 'uploading' || item.phase === 'merging') return 'active';
  return 'normal';
}

function statusText(item: LargeUploadItem) {
  switch (item.phase) {
    case 'cancelled': {
      return $t('system.texts.largeUploadCancelled');
    }
    case 'done': {
      return $t('system.texts.largeUploadDone');
    }
    case 'failed': {
      return $t('system.texts.largeUploadFailedArg0', { arg0: item.error });
    }
    case 'hashing': {
      return $t('system.texts.largeUploadPreparing');
    }
    case 'merging': {
      return $t('system.texts.largeUploadMerging');
    }
    case 'paused': {
      return $t('system.texts.largeUploadPausedArg0', {
        arg0: item.error || $t('system.texts.largeUploadNetworkError'),
      });
    }
    case 'queued': {
      return $t('system.texts.largeUploadQueued');
    }
    default: {
      return item.resumedPercent > 0
        ? $t('system.texts.largeUploadResumedFromArg0', { arg0: item.resumedPercent })
        : $t('system.texts.largeUploadUploading');
    }
  }
}

// 合并中不能取消：服务器已在拼文件；结束（完成、失败、已取消）的文件只能从列表移除。
function cancellable(item: LargeUploadItem) {
  return ['hashing', 'paused', 'queued', 'uploading'].includes(item.phase);
}

function removable(item: LargeUploadItem) {
  return ['cancelled', 'done', 'failed'].includes(item.phase);
}
</script>

<template>
  <div v-if="items.length > 0" class="flex w-full flex-col gap-1" data-large-uploads>
    <div class="text-muted-foreground text-xs">{{ $t('system.texts.largeUploadHint') }}</div>
    <div
      v-for="item in items"
      :key="item.key"
      class="flex flex-wrap items-center gap-x-3 text-sm"
      :data-large-upload="item.phase"
    >
      <span class="max-w-64 truncate" :title="item.name">{{ item.name }}</span>
      <a-progress
        class="!m-0 w-40"
        :percent="percent(item)"
        size="small"
        :status="progressStatus(item)"
      />
      <span class="text-muted-foreground">{{ statusText(item) }}</span>
      <a-button
        v-if="item.phase === 'paused'"
        size="small"
        type="link"
        data-large-upload-action="resume"
        @click="emit('resume', item.key)"
      >
        {{ $t('system.texts.largeUploadResume') }}
      </a-button>
      <a-button
        v-if="cancellable(item)"
        danger
        size="small"
        type="link"
        data-large-upload-action="cancel"
        @click="emit('cancel', item.key)"
      >
        {{ $t('system.texts.largeUploadCancel') }}
      </a-button>
      <a-button
        v-if="removable(item)"
        size="small"
        type="link"
        data-large-upload-action="remove"
        @click="emit('remove', item.key)"
      >
        {{ $t('system.texts.largeUploadRemove') }}
      </a-button>
    </div>
  </div>
</template>

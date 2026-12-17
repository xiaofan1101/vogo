<script lang="ts" setup>
import type { GalleryApi } from '#/api/system/gallery';

import { computed } from 'vue';

import { formatDateTime } from '@vben/utils';

import DictTag from '#/components/dict-tag.vue';
import ListThumbnail from '#/components/list-thumbnail.vue';
import { useFieldAccess } from '#/composables/use-field-access';
import { $t } from '#/locales';
import { formatAuditActor } from '#/utils/audit-columns';

import { GALLERY_STATUS_ENABLED } from './gallery-image';

defineOptions({ name: 'GalleryImageCard' });

const props = defineProps<{
  item: GalleryApi.Item;
  selectable?: boolean;
}>();

const emit = defineEmits<{
  delete: [item: GalleryApi.Item];
  edit: [item: GalleryApi.Item];
  preview: [item: GalleryApi.Item];
}>();

const { canView } = useFieldAccess();
const previewName = computed(() =>
  canView('name') ? props.item.name : $t('system.texts.preview'),
);
const isEnabled = computed(() => props.item.status === GALLERY_STATUS_ENABLED);
const uploadedText = computed(() =>
  $t('gallery.uploadedBy', {
    name: formatAuditActor(props.item.createdBy, props.item.createdByName),
    time: formatDateTime(props.item.createdAt),
  }),
);
</script>

<template>
  <article class="gallery-card relative flex flex-col overflow-hidden rounded-lg border bg-card">
    <a-checkbox
      v-if="selectable"
      class="absolute start-2 top-2 z-10 rounded bg-card px-1"
      :value="item.id"
      :aria-label="canView('name') ? item.name : item.id"
    />
    <button
      class="gallery-card__cover bg-muted"
      :class="{ 'gallery-card__cover--disabled': canView('status') && !isEnabled }"
      :aria-label="$t('gallery.previewImage', { name: previewName })"
      :disabled="!item.url"
      type="button"
      @click="emit('preview', item)"
    >
      <ListThumbnail v-if="item.url" class="size-full" :name="previewName" :src="item.url" />
      <span v-else class="text-xs text-muted-foreground">
        {{ $t('gallery.imageUnavailable') }}
      </span>
    </button>
    <div class="flex flex-1 flex-col gap-2 p-3">
      <div v-if="canView('name')" class="truncate font-medium" :title="item.name">
        {{ item.name }}
      </div>
      <div class="flex flex-wrap items-center gap-1 text-xs text-muted-foreground">
        <a-tag v-if="item.source === 'platform'" class="m-0" color="blue">
          {{ $t('gallery.builtIn') }}
        </a-tag>
        <DictTag
          v-if="canView('status')"
          class="m-0"
          type="sys_common_status"
          :value="item.status"
        />
        <span v-if="canView('sort')">{{ $t('gallery.sortValue', { sort: item.sort }) }}</span>
      </div>
      <div
        v-if="item.editable && canView('createdAt')"
        class="truncate text-xs text-muted-foreground"
        :title="uploadedText"
      >
        {{ uploadedText }}
      </div>
      <div v-if="item.editable" class="mt-auto flex justify-end gap-1" data-gallery-actions>
        <a-button
          v-access:code="'system:gallery:edit'"
          size="small"
          type="link"
          @click="emit('edit', item)"
        >
          {{ $t('system.texts.edit') }}
        </a-button>
        <a-button
          v-access:code="'system:gallery:delete'"
          danger
          size="small"
          type="link"
          @click="emit('delete', item)"
        >
          {{ $t('system.texts.delete') }}
        </a-button>
      </div>
    </div>
  </article>
</template>

<style scoped>
.gallery-card__cover {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 100%;
  aspect-ratio: 16 / 9;
  padding: 0;
  overflow: hidden;
  cursor: zoom-in;
  border: 0;
}

.gallery-card__cover:disabled {
  cursor: default;
}

.gallery-card__cover--disabled .list-thumbnail {
  opacity: 0.5;
}
</style>

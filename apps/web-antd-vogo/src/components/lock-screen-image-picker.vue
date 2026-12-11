<script setup lang="ts">
import type { LockScreenApi } from '#/api/core/lock-screen';

import { computed, onMounted, ref } from 'vue';

import { getLockScreenImagesApi } from '#/api/core/lock-screen';
import { $t } from '#/locales';

defineOptions({ name: 'LockScreenImagePicker' });

const props = defineProps<{
  disabled?: boolean;
  /** 图片 ID；空字符串或 "0" 表示未指定。 */
  modelValue?: string;
}>();

const emit = defineEmits<{ 'update:modelValue': [value: string] }>();

const images = ref<LockScreenApi.Image[]>([]);
const loaded = ref(false);
const selected = computed(() =>
  props.modelValue && props.modelValue !== '0' ? props.modelValue : '',
);
const unavailable = computed(
  () =>
    loaded.value && !!selected.value && !images.value.some((image) => image.id === selected.value),
);

onMounted(async () => {
  try {
    images.value = await getLockScreenImagesApi();
  } finally {
    loaded.value = true;
  }
});

function select(id: string) {
  if (!props.disabled) emit('update:modelValue', id);
}
</script>

<template>
  <div class="lock-screen-image-picker">
    <div class="lock-screen-image-picker__grid" role="radiogroup">
      <button
        :aria-checked="!selected"
        :disabled="disabled"
        class="lock-screen-image-picker__option lock-screen-image-picker__none"
        role="radio"
        type="button"
        @click="select('')"
      >
        {{ $t('system.texts.lockScreenImageNone') }}
      </button>
      <button
        v-for="image in images"
        :key="image.id"
        :aria-checked="selected === image.id"
        :disabled="disabled"
        :title="image.name"
        class="lock-screen-image-picker__option"
        role="radio"
        type="button"
        @click="select(image.id)"
      >
        <img :src="image.url" alt="" class="lock-screen-image-picker__image" loading="lazy" />
        <span class="lock-screen-image-picker__name">{{ image.name }}</span>
        <a-tag v-if="image.source === 'platform'" class="lock-screen-image-picker__tag">
          {{ $t('system.texts.lockScreenPlatformImage') }}
        </a-tag>
      </button>
    </div>
    <p v-if="unavailable" class="lock-screen-image-picker__hint">
      {{ $t('system.texts.lockScreenImageUnavailable') }}
    </p>
    <p v-else-if="loaded && images.length === 0" class="lock-screen-image-picker__hint">
      {{ $t('system.texts.lockScreenNoImages') }}
    </p>
  </div>
</template>

<style scoped>
.lock-screen-image-picker__grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(7.5rem, 1fr));
  gap: 0.75rem;
}

.lock-screen-image-picker__option {
  position: relative;
  display: flex;
  flex-direction: column;
  overflow: hidden;
  text-align: start;
  background: hsl(var(--card));
  border: 1px solid hsl(var(--border));
  border-radius: var(--radius);
}

.lock-screen-image-picker__option[aria-checked='true'] {
  border-color: hsl(var(--primary));
  box-shadow: 0 0 0 2px hsl(var(--primary) / 30%);
}

.lock-screen-image-picker__option:focus-visible {
  outline: 2px solid hsl(var(--primary));
  outline-offset: 2px;
}

.lock-screen-image-picker__option:disabled {
  cursor: not-allowed;
  opacity: 0.6;
}

.lock-screen-image-picker__none {
  align-items: center;
  justify-content: center;
  min-height: 5.5rem;
  padding: 0.5rem;
  font-size: 0.75rem;
  color: hsl(var(--muted-foreground));
  text-align: center;
}

.lock-screen-image-picker__image {
  width: 100%;
  aspect-ratio: 16 / 9;
  object-fit: cover;
}

.lock-screen-image-picker__name {
  padding: 0.25rem 0.5rem;
  overflow: hidden;
  text-overflow: ellipsis;
  font-size: 0.75rem;
  white-space: nowrap;
}

.lock-screen-image-picker__tag {
  position: absolute;
  inset-inline-end: 0;
  top: 0.25rem;
}

.lock-screen-image-picker__hint {
  margin-top: 0.5rem;
  font-size: 0.75rem;
  color: hsl(var(--muted-foreground));
}
</style>

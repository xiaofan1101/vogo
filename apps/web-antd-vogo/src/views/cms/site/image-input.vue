<script lang="ts" setup>
import { computed } from 'vue';

import { isPreviewableImage } from './section-schema';

defineOptions({ name: 'CmsSiteImageInput' });

defineProps<{ placeholder?: string }>();

const image = defineModel<string>({ required: true });
const previewable = computed(() => isPreviewableImage(image.value));
</script>

<template>
  <div class="flex items-center gap-2">
    <a-input v-model:value="image" :maxlength="512" :placeholder="placeholder" />
    <img v-if="previewable" alt="" class="site-image-preview" :src="image.trim()" />
  </div>
</template>

<style scoped>
.site-image-preview {
  flex: none;
  width: 56px;
  height: 36px;
  object-fit: cover;
  border: 1px solid hsl(var(--border));
  border-radius: 4px;
}
</style>

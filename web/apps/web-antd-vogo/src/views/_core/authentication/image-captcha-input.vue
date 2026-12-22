<script setup lang="ts">
interface Props {
  /** 验证码图片（data URL） */
  image?: string;
  loading?: boolean;
  placeholder?: string;
  /** 刷新按钮的提示文字 */
  refreshLabel?: string;
}

defineOptions({ name: 'ImageCaptchaInput' });

withDefaults(defineProps<Props>(), {
  image: '',
  loading: false,
  placeholder: '',
  refreshLabel: '',
});

const emit = defineEmits<{ refresh: [] }>();
const model = defineModel<string>({ default: '' });
</script>

<template>
  <div class="flex w-full items-center gap-2">
    <a-input
      v-model:value="model"
      autocomplete="off"
      class="flex-1"
      size="large"
      :maxlength="8"
      :placeholder="placeholder"
      data-testid="captcha-answer"
    />
    <button
      type="button"
      class="flex h-10 w-[120px] shrink-0 cursor-pointer items-center justify-center overflow-hidden rounded border bg-white p-0"
      :aria-label="refreshLabel"
      :disabled="loading"
      :title="refreshLabel"
      data-testid="captcha-refresh"
      @click="emit('refresh')"
    >
      <img v-if="image" :src="image" alt="" class="h-full w-full object-contain" />
      <span v-else class="px-1 text-xs text-gray-500">{{ refreshLabel }}</span>
    </button>
  </div>
</template>

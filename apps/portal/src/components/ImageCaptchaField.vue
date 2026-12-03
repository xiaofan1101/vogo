<script lang="ts" setup>
import { copy } from '../copy';

defineOptions({ name: 'ImageCaptchaField' });

defineProps<{ image: string; loading: boolean }>();
const emit = defineEmits<{ refresh: [] }>();
const answer = defineModel<string>({ required: true });
</script>

<template>
  <div class="captcha-row">
    <input
      v-model="answer"
      autocomplete="off"
      maxlength="8"
      :aria-label="copy.captchaPlaceholder"
      :placeholder="copy.captchaPlaceholder"
    />
    <button
      class="captcha-image"
      type="button"
      :aria-label="copy.captchaRefresh"
      :disabled="loading"
      :title="copy.captchaRefresh"
      @click="emit('refresh')"
    >
      <img v-if="image" alt="" :src="image" />
      <span v-else>{{ copy.captchaRefresh }}</span>
    </button>
  </div>
</template>

<script setup lang="ts">
import { toRef } from 'vue';

import { useQRCode } from '@vueuse/integrations/useQRCode';

interface Props {
  /** 图片的替代文本 */
  alt?: string;
  /** 显示尺寸（像素） */
  size?: number;
  /** 二维码内容，在浏览器本地生成图片，不发给任何服务 */
  value: string;
}

defineOptions({ name: 'QrCodeImage' });

const props = withDefaults(defineProps<Props>(), {
  alt: '',
  size: 180,
});

const qrcode = useQRCode(toRef(props, 'value'), {
  errorCorrectionLevel: 'M',
  margin: 2,
});
</script>

<template>
  <img
    v-if="qrcode"
    :alt="alt"
    :height="size"
    :src="qrcode"
    :width="size"
    class="rounded border bg-white"
    data-testid="qrcode-image"
  />
</template>

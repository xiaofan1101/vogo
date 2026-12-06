<script setup lang="ts">
import type { UserApi } from '#/api/system/user';

import { onBeforeUnmount, ref } from 'vue';

import { VCropper } from '@vben/common-ui';
import { IconifyIcon } from '@vben/icons';

import { message } from 'ant-design-vue';

import { uploadUserAvatarApi } from '#/api/system/user';
import { $t } from '#/locales';

defineOptions({ name: 'AvatarUpload' });

const props = withDefaults(
  defineProps<{
    disabled?: boolean;
    /** 没有头像时显示的文字（通常是姓名的第一个字） */
    fallback?: string;
    /** 头像直径，像素 */
    size?: number;
    src?: string;
  }>(),
  { disabled: false, fallback: '', size: 96, src: '' },
);

const emit = defineEmits<{
  /** 头像图片已上传，返回附件；由页面决定设为谁的头像 */
  uploaded: [result: UserApi.AvatarUploadResult];
}>();

/** 与后端头像限制一致：JPG、PNG、WEBP，不超过 2MB。裁剪后统一转成 512 像素的 PNG 上传。 */
const MAX_BYTES = 2 * 1024 * 1024;
const CROP_SIZE = 512;
const ACCEPT = '.jpg,.jpeg,.png,.webp,image/jpeg,image/png,image/webp';

const fileInput = ref<HTMLInputElement>();
const cropperRef = ref<InstanceType<typeof VCropper> | null>(null);
const cropOpen = ref(false);
const cropSource = ref('');
const uploading = ref(false);

function clearCropSource() {
  if (cropSource.value) URL.revokeObjectURL(cropSource.value);
  cropSource.value = '';
}

function choose() {
  if (props.disabled || uploading.value) return;
  fileInput.value?.click();
}

function handleFileChange(event: Event) {
  const input = event.target as HTMLInputElement;
  const file = input.files?.[0];
  // 清空选择，下次选同一个文件也能触发。
  input.value = '';
  if (!file) return;
  if (!/\.(?:jpe?g|png|webp)$/i.test(file.name)) {
    message.warning($t('core.avatarUpload.typeInvalid'));
    return;
  }
  if (file.size > MAX_BYTES) {
    message.warning($t('core.avatarUpload.sizeInvalid'));
    return;
  }
  clearCropSource();
  cropSource.value = URL.createObjectURL(file);
  cropOpen.value = true;
}

function cancelCrop() {
  cropOpen.value = false;
  clearCropSource();
}

async function confirmCrop() {
  const cropper = cropperRef.value;
  if (!cropper) return;
  uploading.value = true;
  try {
    const cropped = await cropper.getCropImage('image/png', 0.92, 'blob', CROP_SIZE, CROP_SIZE);
    if (!(cropped instanceof Blob) || cropped.size === 0) {
      message.error($t('core.avatarUpload.cropFailed'));
      return;
    }
    const file = new File([cropped], `avatar-${Date.now()}.png`, { type: 'image/png' });
    const result = await uploadUserAvatarApi(file);
    cropOpen.value = false;
    clearCropSource();
    emit('uploaded', result);
  } catch {
    // 上传失败的原因由请求层提示；裁剪窗口保留，可以直接重试。
  } finally {
    uploading.value = false;
  }
}

onBeforeUnmount(clearCropSource);

defineExpose({ choose });
</script>

<template>
  <div class="avatar-upload" :style="{ width: `${size}px`, height: `${size}px` }">
    <button
      type="button"
      class="avatar-upload__trigger"
      :aria-label="$t('core.avatarUpload.change')"
      :disabled="disabled || uploading"
      @click="choose"
    >
      <a-avatar :size="size" :src="src || undefined" class="avatar-upload__image">
        <span :style="{ fontSize: `${Math.round(size / 2.6)}px` }">{{ fallback }}</span>
      </a-avatar>
      <span v-if="!disabled" class="avatar-upload__overlay">
        <IconifyIcon icon="lucide:camera" class="size-5" />
        <span class="text-xs">{{ $t('core.avatarUpload.change') }}</span>
      </span>
    </button>
    <input
      ref="fileInput"
      class="hidden"
      type="file"
      :accept="ACCEPT"
      data-test="avatar-upload-input"
      @change="handleFileChange"
    />
    <a-modal
      :open="cropOpen"
      :title="$t('core.avatarUpload.cropTitle')"
      :confirm-loading="uploading"
      :mask-closable="false"
      destroy-on-close
      width="520px"
      @cancel="cancelCrop"
      @ok="confirmCrop"
    >
      <VCropper
        v-if="cropSource"
        ref="cropperRef"
        :img="cropSource"
        aspect-ratio="1:1"
        class="avatar-upload__cropper"
      />
      <p class="mb-0 mt-3 text-xs text-muted-foreground">{{ $t('core.avatarUpload.formats') }}</p>
    </a-modal>
  </div>
</template>

<style scoped>
.avatar-upload {
  position: relative;
  flex: none;
}

.avatar-upload__trigger {
  position: relative;
  display: block;
  width: 100%;
  height: 100%;
  padding: 0;
  overflow: hidden;
  cursor: pointer;
  background: none;
  border: 0;
  border-radius: 9999px;
}

.avatar-upload__trigger:disabled {
  cursor: default;
}

.avatar-upload__trigger:focus-visible {
  outline: 2px solid hsl(var(--primary));
  outline-offset: 2px;
}

.avatar-upload__image {
  font-weight: 600;
  color: hsl(var(--primary));
  background: hsl(var(--primary) / 12%);
}

.avatar-upload__overlay {
  position: absolute;
  inset: 0;
  display: flex;
  flex-direction: column;
  gap: 2px;
  align-items: center;
  justify-content: center;
  color: #fff;
  background: rgb(0 0 0 / 45%);
  opacity: 0;
  transition: opacity 0.15s ease;
}

.avatar-upload__trigger:hover .avatar-upload__overlay,
.avatar-upload__trigger:focus-visible .avatar-upload__overlay {
  opacity: 1;
}

.avatar-upload__cropper {
  height: 320px;
}

@media (prefers-reduced-motion: reduce) {
  .avatar-upload__overlay {
    transition: none;
  }
}
</style>

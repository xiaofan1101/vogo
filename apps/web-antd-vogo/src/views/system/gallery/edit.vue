<script lang="ts" setup>
import type { UploadProps } from 'ant-design-vue';

import type { GalleryUploadProblem } from './gallery-image';

import type { GalleryApi } from '#/api/system/gallery';

import { computed, nextTick, ref, watch } from 'vue';

import { message, Upload } from 'ant-design-vue';

import { createGalleryImageApi, updateGalleryImageApi } from '#/api/system/gallery';
import DictSelect from '#/components/dict-select.vue';
import { $t } from '#/locales';

import {
  GALLERY_IMAGE_ACCEPT,
  GALLERY_IMAGE_MAX_MB,
  GALLERY_NAME_MAX_LENGTH,
  GALLERY_SORT_MAX,
  GALLERY_STATUS_ENABLED,
  galleryNameFromFile,
  galleryUploadProblem,
} from './gallery-image';

defineOptions({ name: 'GalleryImageEdit' });

/** 传入 record 时编辑该图片，否则上传新图片。 */
const props = defineProps<{
  record?: GalleryApi.Item;
}>();

const emit = defineEmits<{
  success: [];
}>();

const open = defineModel<boolean>('open', { default: false });

interface FormState {
  file?: File;
  name: string;
  /** 清空排序输入框时为 null，提交时按 0 处理。 */
  sort: null | number;
  status: number;
}

function emptyForm(): FormState {
  return { name: '', sort: 0, status: GALLERY_STATUS_ENABLED };
}

const confirmLoading = ref(false);
const formRef = ref();
const formState = ref<FormState>(emptyForm());
/** 最近一次按文件名自动填入的名称；用户改过名称后再换文件不覆盖。 */
const prefilledName = ref('');
const fileList = computed<UploadProps['fileList']>(() => {
  const file = formState.value.file;
  return file ? [{ name: file.name, status: 'done', uid: 'gallery-upload' }] : [];
});

const rules = computed(() => ({
  file: [
    {
      required: true,
      trigger: 'change',
      validator: () =>
        formState.value.file
          ? Promise.resolve()
          : Promise.reject(new Error($t('gallery.selectImageRequired'))),
    },
  ],
  name: [
    {
      message: $t('gallery.enterImageName'),
      required: true,
      trigger: 'blur',
      whitespace: true,
    },
  ],
}));

watch(open, async (isOpen) => {
  if (!isOpen) return;
  prefilledName.value = '';
  formState.value = props.record
    ? { name: props.record.name, sort: props.record.sort, status: props.record.status }
    : emptyForm();
  await nextTick();
  formRef.value?.clearValidate();
});

function uploadProblemText(file: File, problem: GalleryUploadProblem) {
  return problem === 'tooLarge'
    ? $t('gallery.fileTooLarge', { name: file.name, size: GALLERY_IMAGE_MAX_MB })
    : $t('gallery.fileTypeNotAllowed', { name: file.name });
}

/** 只在本地选中文件，确认时随表单一起上传；不符合大小或格式的文件直接拒绝。 */
function handleBeforeUpload(file: File) {
  const problem = galleryUploadProblem(file);
  if (problem) {
    message.error(uploadProblemText(file, problem));
    return Upload.LIST_IGNORE;
  }
  const current = formState.value;
  const shouldPrefill = !current.name.trim() || current.name === prefilledName.value;
  const name = shouldPrefill ? galleryNameFromFile(file.name) : current.name;
  prefilledName.value = shouldPrefill ? name : prefilledName.value;
  formState.value = { ...current, file, name };
  void formRef.value?.validateFields(['file']).catch(() => undefined);
  return false;
}

function handleRemove() {
  formState.value = { ...formState.value, file: undefined };
  return true;
}

async function validate() {
  try {
    await formRef.value?.validateFields();
    return true;
  } catch {
    return false;
  }
}

async function save() {
  const { file, name, sort, status } = formState.value;
  const payload = { name: name.trim(), sort: sort ?? 0, status };
  if (props.record) {
    await updateGalleryImageApi({ ...payload, id: props.record.id });
  } else if (file) {
    await createGalleryImageApi({ ...payload, file });
  }
}

async function handleOk() {
  if (!(await validate())) return;
  confirmLoading.value = true;
  try {
    await save();
    message.success($t('system.texts.operationSuccessful'));
    open.value = false;
    emit('success');
  } finally {
    confirmLoading.value = false;
  }
}
</script>

<template>
  <a-modal
    v-model:open="open"
    :confirm-loading="confirmLoading"
    :title="record ? $t('gallery.editImage') : $t('gallery.upload')"
    @ok="handleOk"
  >
    <a-form ref="formRef" :label-col="{ span: 5 }" :model="formState" :rules="rules">
      <a-form-item
        v-if="!record"
        :extra="$t('gallery.uploadHint', { size: GALLERY_IMAGE_MAX_MB })"
        :label="$t('gallery.image')"
        name="file"
      >
        <a-upload
          :accept="GALLERY_IMAGE_ACCEPT"
          :before-upload="handleBeforeUpload"
          :file-list="fileList"
          :max-count="1"
          @remove="handleRemove"
        >
          <a-button>{{ $t('gallery.selectImage') }}</a-button>
        </a-upload>
      </a-form-item>
      <a-form-item :label="$t('gallery.imageName')" name="name">
        <a-input
          v-model:value="formState.name"
          :maxlength="GALLERY_NAME_MAX_LENGTH"
          :placeholder="$t('gallery.enterImageName')"
        />
      </a-form-item>
      <a-form-item :label="$t('system.texts.sortOrder')" name="sort">
        <a-input-number
          v-model:value="formState.sort"
          :max="GALLERY_SORT_MAX"
          :min="0"
          :placeholder="$t('system.texts.enterASortOrder')"
          :precision="0"
          style="width: 100%"
        />
      </a-form-item>
      <a-form-item :label="$t('system.texts.status')" name="status">
        <DictSelect
          v-model:value="formState.status"
          :placeholder="$t('system.texts.selectAStatus')"
          type="sys_common_status"
          value-type="number"
        />
      </a-form-item>
    </a-form>
  </a-modal>
</template>

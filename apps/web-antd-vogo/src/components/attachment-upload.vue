<script setup lang="ts">
import type { FileType } from 'ant-design-vue/es/upload/interface';

import { computed, onBeforeUnmount, ref, watch } from 'vue';

import { Form, message, Upload } from 'ant-design-vue';
import attrAccept from 'ant-design-vue/es/vc-upload/attr-accept';

import { signAttachmentUrlApi, uploadAttachmentApi } from '#/api/system/attachment';
import { $t } from '#/locales';
import { joinList } from '#/utils/list-text';

import AttachmentCell from './attachment-cell.vue';

defineOptions({ name: 'AttachmentUpload' });

const props = defineProps<{
  accept?: string;
  disabled?: boolean;
  kind: 'file' | 'image';
  limit?: number;
  multiple?: boolean;
  /** 详情已批量签名的预览，不把这些只读字段写回编辑请求。 */
  previews?: Record<string, string>;
}>();
const emit = defineEmits<{ uploading: [active: boolean] }>();
const value = defineModel<string | string[] | undefined>('value');

const field = Form.useInjectFormItemContext();
const maxCount = computed(() =>
  props.multiple ? Math.min(20, Math.max(1, Math.floor(props.limit || 5))) : 1,
);
const accept = computed(() => props.accept || (props.kind === 'image' ? 'image/*' : ''));
const ids = computed(() => {
  const current = value.value;
  if (Array.isArray(current)) return [...current];
  return current && current !== '0' ? [current] : [];
});
const uploading = ref(false);
watch(uploading, (active) => emit('uploading', active), { flush: 'sync' });
const failed = ref<string[]>([]);
const names = ref(new Map<string, string>());
const urls = ref(new Map<string, string>());
let sequence = 0;
let uploadedIds: string[] | undefined;

function invalidateUpload() {
  ++sequence;
  uploadedIds = undefined;
  uploading.value = false;
  failed.value = [];
}

watch([() => props.disabled, accept, maxCount, () => props.multiple], invalidateUpload);
onBeforeUnmount(invalidateUpload);

watch(
  [ids, () => props.kind, () => props.previews],
  ([selected, kind], [, oldKind], onCleanup) => {
    // 部分成功时保留本批次的失败提示，后续外部换值或清空字段时丢弃旧提示。
    const written = uploadedIds;
    uploadedIds = undefined;
    const ownUpdate =
      written?.length === selected.length && selected.every((id, i) => id === written[i]);
    if (!ownUpdate || kind !== oldKind) invalidateUpload();
    let active = true;
    onCleanup(() => {
      active = false;
    });
    if (kind !== oldKind) urls.value.clear();
    for (const map of [urls.value, names.value]) {
      for (const id of map.keys()) {
        if (!selected.includes(id)) map.delete(id);
      }
    }
    for (const id of selected) {
      const preview = props.previews?.[id];
      if (preview) urls.value.set(id, preview);
      if (urls.value.has(id)) continue;
      signAttachmentUrlApi(id, kind === 'image' ? 'inline' : 'attachment')
        .then(({ url }) => {
          if (active) urls.value.set(id, url);
        })
        .catch(() => {
          // 请求层提示，保留 ID 和移除入口，不因签名失败丢失附件。
        });
    }
  },
  { immediate: true },
);

function update(ids: string[]) {
  value.value = props.multiple ? ids : (ids[0] ?? '');
  field.onFieldChange();
}

function remove(index: number) {
  if (props.disabled || uploading.value) return;
  failed.value = [];
  update(ids.value.filter((_, i) => i !== index));
}

async function uploadBatch(files: FileType[]) {
  if (props.disabled || uploading.value) return;
  failed.value = [];
  if (ids.value.length + files.length > maxCount.value) {
    message.warning($t('core.attachmentUpload.limit', { count: maxCount.value }));
    return;
  }
  const current = ++sequence;
  const uploaded: string[] = [];
  uploading.value = true;
  // 按选取顺序依次上传。切换记录或清空字段后，不再把旧请求的 ID 写入新记录。
  try {
    for (const file of files) {
      if (
        !attrAccept(file, accept.value) ||
        (props.kind === 'image' && !file.type.startsWith('image/'))
      ) {
        message.warning($t('system.texts.fileTypeNotAllowedArg0', { arg0: file.name }));
        continue;
      }
      try {
        const { id } = await uploadAttachmentApi(file);
        if (current !== sequence) return;
        names.value.set(id, file.name);
        uploaded.push(id);
      } catch {
        if (current !== sequence) return;
        // 请求层负责提示具体原因，表单列出本批次失败的文件。
        failed.value.push(file.name);
      }
    }
    if (uploaded.length > 0) {
      uploadedIds = [...ids.value, ...uploaded];
      update(uploadedIds);
    }
  } finally {
    if (current === sequence) uploading.value = false;
  }
}

function beforeUpload(file: FileType, files: FileType[]) {
  // Ant Design 对同一批文件逐个调用 beforeUpload，只在第一次接管整批。
  if (file === files[0]) void uploadBatch(files);
  return Upload.LIST_IGNORE;
}
</script>

<template>
  <div class="flex flex-col gap-2">
    <div v-for="(id, index) in ids" :key="id" class="flex min-w-0 items-center gap-2">
      <AttachmentCell
        :kind="kind"
        :name="names.get(id) || $t('core.attachmentUpload.file', { id })"
        :url="urls.get(id)"
        class="min-w-0"
      />
      <a-button
        v-if="!disabled"
        :disabled="uploading || undefined"
        size="small"
        type="link"
        @click="remove(index)"
      >
        {{ $t('system.texts.largeUploadRemove') }}
      </a-button>
    </div>
    <a-upload
      v-if="ids.length < maxCount"
      :id="field.id.value"
      :accept="accept"
      :before-upload="beforeUpload"
      :disabled="disabled || uploading || undefined"
      :file-list="[]"
      :max-count="maxCount"
      :multiple="multiple"
      :show-upload-list="false"
    >
      <a-button :disabled="disabled || undefined" :loading="uploading">
        {{ uploading ? $t('system.texts.largeUploadUploading') : $t('system.texts.uploadFile') }}
      </a-button>
    </a-upload>
    <span v-if="failed.length" class="text-destructive" role="alert">
      {{ $t('core.attachmentUpload.failed', { names: joinList(failed) }) }}
    </span>
  </div>
</template>

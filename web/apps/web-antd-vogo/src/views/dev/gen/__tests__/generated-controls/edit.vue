<!-- vogo:generated -->
<script lang="ts" setup>
import type { FormInstance } from 'ant-design-vue';

import type { GenControlMatrixApi } from './api';

import { computed, ref, watch } from 'vue';

import { VbenTiptap } from '@vben/plugins/tiptap';

import { message } from 'ant-design-vue';

import AttachmentUpload from '#/components/attachment-upload.vue';
import ColorInput from '#/components/color-input.vue';
import DictCheckbox from '#/components/dict-checkbox.vue';
import DictRadio from '#/components/dict-radio.vue';
import DictSelect from '#/components/dict-select.vue';
import FormDrawer from '#/components/form-drawer.vue';
import FormIconPicker from '#/components/form-icon-picker.vue';
import FormSection from '#/components/form-section.vue';
import ReferenceCascader from '#/components/reference-cascader.vue';
import ReferenceSelect from '#/components/reference-select.vue';
import { useFieldAccess } from '#/composables/use-field-access';
import { $t } from '#/locales';
import { createDatePickerPresets } from '#/utils/date-picker-presets';
import { attachmentPreviews, generatedFieldRule, parseJsonField } from '#/utils/generated-form';
import { validateEditorForm } from '#/utils/validate-editor-form';

import {
  createGenControlMatrixApi,
  getGenControlMatrixDetailApi,
  updateGenControlMatrixApi,
} from './api';

defineOptions({ name: 'GenControlMatrixEdit' });

const props = defineProps<{ recordId: null | string }>();
const emit = defineEmits<{ success: [] }>();
const open = defineModel<boolean>('open', { default: false });
const { canEdit } = useFieldAccess();

const loading = ref(false);
const formData = ref<GenControlMatrixApi.EditParams & { payload?: string }>({});
const formRef = ref<FormInstance>();
const previews = ref<Record<string, Record<string, string>>>({});
const uploading = ref(new Set<string>());

function trackUpload(field: string, active: boolean) {
  if (active) uploading.value.add(field);
  else uploading.value.delete(field);
}
let openCount = 0;

const rules = computed(() => ({
  name: [
    {
      required: true,
      message: $t('ui.formRules.required', [
        $t('gencheck.generated.gen_control_matrix.fields.name'),
      ]),
    },
  ],
  quantity: [generatedFieldRule('num', $t('gencheck.generated.gen_control_matrix.rules.quantity'))],
  color: [generatedFieldRule('color', $t('core.colorInput.invalid'))],
  payload: [generatedFieldRule('json', $t('gencheck.generated.gen_control_matrix.rules.payload'))],
  phone: [generatedFieldRule('phone', $t('gencheck.generated.gen_control_matrix.rules.phone'))],
  email: [generatedFieldRule('email', $t('gencheck.generated.gen_control_matrix.rules.email'))],
  ip: [generatedFieldRule('ip', $t('gencheck.generated.gen_control_matrix.rules.ip'))],
  identityCard: [
    generatedFieldRule('idCard', $t('gencheck.generated.gen_control_matrix.rules.identityCard')),
  ],
  digits: [generatedFieldRule('num', $t('gencheck.generated.gen_control_matrix.rules.digits'))],
  amount: [generatedFieldRule('amount', $t('gencheck.generated.gen_control_matrix.rules.amount'))],
}));

// 详情和保存请求按打开次数隔离，迟到的响应不能覆盖新记录。
watch(
  [open, () => props.recordId],
  ([visible, id]) => {
    openCount += 1;
    loading.value = false;
    previews.value = {};
    uploading.value.clear();
    if (!visible) return;
    formRef.value?.clearValidate();
    if (id) {
      void loadRecord(id, openCount);
    } else {
      formData.value = { enabled: false, active: 1, smallSwitch: 1 };
    }
  },
  { immediate: true },
);

async function loadRecord(id: string, opened: number) {
  formData.value = {};
  loading.value = true;
  try {
    const { photoUrl, photosUrls, fileIdUrl, filesUrls, ...record } =
      await getGenControlMatrixDetailApi(id);
    if (opened !== openCount) return;
    previews.value = {
      photo: attachmentPreviews(record.photo, photoUrl),
      photos: attachmentPreviews(record.photos, photosUrls),
      fileId: attachmentPreviews(record.fileId, fileIdUrl),
      files: attachmentPreviews(record.files, filesUrls),
    };
    formData.value = {
      ...record,
      id,
      payload: JSON.stringify(record.payload, null, 2),
    };
  } catch {
    if (opened === openCount) open.value = false;
  } finally {
    if (opened === openCount) loading.value = false;
  }
}

async function handleSubmit() {
  if (!open.value || loading.value || uploading.value.size > 0) return;
  const opened = openCount;
  loading.value = true;
  try {
    if (
      !(await validateEditorForm(formRef.value)) ||
      opened !== openCount ||
      uploading.value.size > 0
    )
      return;
    const { id: recordId, ...fields } = {
      ...formData.value,
      payload: parseJsonField(formData.value.payload),
    };
    await (recordId
      ? updateGenControlMatrixApi({ ...fields, id: recordId })
      : createGenControlMatrixApi(fields));
    message.success($t('ui.actionMessage.operationSuccess'));
    if (opened === openCount) open.value = false;
    emit('success');
  } finally {
    if (opened === openCount) loading.value = false;
  }
}
</script>

<template>
  <FormDrawer
    v-model:open="open"
    :title="
      recordId
        ? $t('ui.actionTitle.edit', [$t('gencheck.generated.gen_control_matrix.title')])
        : $t('ui.actionTitle.create', [$t('gencheck.generated.gen_control_matrix.title')])
    "
    :confirm-loading="loading"
    :ok-disabled="uploading.size > 0"
    width="min(100vw, 1024px)"
    @ok="handleSubmit"
  >
    <a-form
      v-if="!recordId || formData.id"
      ref="formRef"
      :model="formData"
      :rules="rules"
      layout="vertical"
      scroll-to-first-error
    >
      <FormSection :columns="3">
        <a-form-item
          style="--form-span: 2"
          :label="$t('gencheck.generated.gen_control_matrix.fields.name')"
          name="name"
          data-field="name"
        >
          <a-input
            v-model:value="formData.name"
            :maxlength="64"
            :placeholder="$t('gencheck.generated.gen_control_matrix.placeholders.name')"
          />
        </a-form-item>
        <a-form-item
          :label="$t('gencheck.generated.gen_control_matrix.fields.smallValue')"
          name="smallValue"
          data-field="smallValue"
        >
          <a-input-number
            v-model:value="formData.smallValue"
            :min="-12"
            :max="30"
            :precision="0"
            class="w-full"
            :placeholder="
              $t('ui.formRules.required', [
                $t('gencheck.generated.gen_control_matrix.fields.smallValue'),
              ])
            "
          />
        </a-form-item>
        <a-form-item
          :label="$t('gencheck.generated.gen_control_matrix.fields.quantity')"
          name="quantity"
          data-field="quantity"
        >
          <a-input-number
            v-model:value="formData.quantity"
            :precision="0"
            class="w-full"
            :placeholder="
              $t('ui.formRules.required', [
                $t('gencheck.generated.gen_control_matrix.fields.quantity'),
              ])
            "
          />
        </a-form-item>
        <a-form-item
          :label="$t('gencheck.generated.gen_control_matrix.fields.bigValue')"
          name="bigValue"
          data-field="bigValue"
        >
          <a-input-number
            v-model:value="formData.bigValue"
            string-mode
            :precision="0"
            class="w-full"
            :placeholder="
              $t('ui.formRules.required', [
                $t('gencheck.generated.gen_control_matrix.fields.bigValue'),
              ])
            "
          />
        </a-form-item>
        <a-form-item
          :label="$t('gencheck.generated.gen_control_matrix.fields.price')"
          name="price"
          data-field="price"
        >
          <a-input-number
            v-model:value="formData.price"
            string-mode
            :precision="4"
            class="w-full"
            :placeholder="
              $t('ui.formRules.required', [
                $t('gencheck.generated.gen_control_matrix.fields.price'),
              ])
            "
          />
        </a-form-item>
        <a-form-item
          :label="$t('gencheck.generated.gen_control_matrix.fields.memo')"
          name="memo"
          data-field="memo"
        >
          <a-textarea
            v-model:value="formData.memo"
            :placeholder="
              $t('ui.formRules.required', [$t('gencheck.generated.gen_control_matrix.fields.memo')])
            "
            :rows="6"
          />
        </a-form-item>
        <a-form-item
          :label="$t('gencheck.generated.gen_control_matrix.fields.body')"
          name="body"
          data-field="body"
        >
          <VbenTiptap
            v-model="formData.body"
            :editable="canEdit('body')"
            :placeholder="
              $t('ui.formRules.required', [$t('gencheck.generated.gen_control_matrix.fields.body')])
            "
          />
        </a-form-item>
        <a-form-item
          :label="$t('gencheck.generated.gen_control_matrix.fields.icon')"
          name="icon"
          data-field="icon"
        >
          <FormIconPicker
            v-if="canEdit('icon')"
            v-model="formData.icon"
            :placeholder="
              $t('ui.formRules.required', [$t('gencheck.generated.gen_control_matrix.fields.icon')])
            "
          />
          <a-input v-else :value="formData.icon" disabled />
        </a-form-item>
        <a-form-item
          :label="$t('gencheck.generated.gen_control_matrix.fields.color')"
          name="color"
          data-field="color"
        >
          <ColorInput
            v-model:value="formData.color"
            :placeholder="
              $t('ui.formRules.required', [
                $t('gencheck.generated.gen_control_matrix.fields.color'),
              ])
            "
          />
        </a-form-item>
        <a-form-item
          :label="$t('gencheck.generated.gen_control_matrix.fields.enabled')"
          name="enabled"
          data-field="enabled"
        >
          <a-switch v-model:checked="formData.enabled" />
        </a-form-item>
        <a-form-item
          :label="$t('gencheck.generated.gen_control_matrix.fields.active')"
          name="active"
          data-field="active"
        >
          <a-switch v-model:checked="formData.active" :checked-value="1" :un-checked-value="0" />
        </a-form-item>
        <a-form-item
          :label="$t('gencheck.generated.gen_control_matrix.fields.rating')"
          name="rating"
          data-field="rating"
        >
          <a-rate v-model:value="formData.rating" :count="7" />
        </a-form-item>
        <a-form-item
          :label="$t('gencheck.generated.gen_control_matrix.fields.day')"
          name="day"
          data-field="day"
        >
          <a-date-picker
            v-model:value="formData.day"
            :placeholder="
              $t('ui.formRules.required', [$t('gencheck.generated.gen_control_matrix.fields.day')])
            "
            value-format="YYYY-MM-DD"
            class="w-full"
          />
        </a-form-item>
        <a-form-item
          :label="$t('gencheck.generated.gen_control_matrix.fields.startedAt')"
          name="startedAt"
          data-field="startedAt"
        >
          <a-date-picker
            v-model:value="formData.startedAt"
            :placeholder="
              $t('ui.formRules.required', [
                $t('gencheck.generated.gen_control_matrix.fields.startedAt'),
              ])
            "
            value-format="YYYY-MM-DDTHH:mm:ssZ"
            :presets="createDatePickerPresets()"
            show-time
            class="w-full"
          />
        </a-form-item>
        <a-form-item
          :label="$t('gencheck.generated.gen_control_matrix.fields.zonedAt')"
          name="zonedAt"
          data-field="zonedAt"
        >
          <a-date-picker
            v-model:value="formData.zonedAt"
            :placeholder="
              $t('ui.formRules.required', [
                $t('gencheck.generated.gen_control_matrix.fields.zonedAt'),
              ])
            "
            value-format="YYYY-MM-DDTHH:mm:ssZ"
            :presets="createDatePickerPresets()"
            show-time
            class="w-full"
          />
        </a-form-item>
        <a-form-item
          :label="$t('gencheck.generated.gen_control_matrix.fields.state')"
          name="state"
          data-field="state"
        >
          <DictSelect
            v-model:value="formData.state"
            type="sys_common_status"
            allow-clear
            :placeholder="
              $t('ui.formRules.selectRequired', [
                $t('gencheck.generated.gen_control_matrix.fields.state'),
              ])
            "
          />
        </a-form-item>
        <a-form-item
          :label="$t('gencheck.generated.gen_control_matrix.fields.choice')"
          name="choice"
          data-field="choice"
        >
          <DictRadio v-model:value="formData.choice" type="sys_common_status" value-type="number" />
        </a-form-item>
        <a-form-item
          :label="$t('gencheck.generated.gen_control_matrix.fields.states')"
          name="states"
          data-field="states"
        >
          <DictSelect
            v-model:value="formData.states"
            type="sys_common_status"
            mode="multiple"
            allow-clear
            :placeholder="
              $t('ui.formRules.selectRequired', [
                $t('gencheck.generated.gen_control_matrix.fields.states'),
              ])
            "
          />
        </a-form-item>
        <a-form-item
          :label="$t('gencheck.generated.gen_control_matrix.fields.choices')"
          name="choices"
          data-field="choices"
        >
          <DictCheckbox v-model:value="formData.choices" type="sys_common_status" />
        </a-form-item>
        <a-form-item
          :label="$t('gencheck.generated.gen_control_matrix.fields.userId')"
          name="userId"
          data-field="userId"
        >
          <ReferenceSelect
            v-model:value="formData.userId"
            table="admin_user"
            :placeholder="
              $t('ui.formRules.selectRequired', [
                $t('gencheck.generated.gen_control_matrix.fields.userId'),
              ])
            "
          />
        </a-form-item>
        <a-form-item
          :label="$t('gencheck.generated.gen_control_matrix.fields.users')"
          name="users"
          data-field="users"
        >
          <ReferenceSelect
            v-model:value="formData.users"
            table="admin_user"
            mode="multiple"
            :placeholder="
              $t('ui.formRules.selectRequired', [
                $t('gencheck.generated.gen_control_matrix.fields.users'),
              ])
            "
          />
        </a-form-item>
        <a-form-item
          :label="$t('gencheck.generated.gen_control_matrix.fields.deptId')"
          name="deptId"
          data-field="deptId"
        >
          <ReferenceSelect
            v-model:value="formData.deptId"
            table="admin_dept"
            tree
            :placeholder="
              $t('ui.formRules.selectRequired', [
                $t('gencheck.generated.gen_control_matrix.fields.deptId'),
              ])
            "
          />
        </a-form-item>
        <a-form-item
          :label="$t('gencheck.generated.gen_control_matrix.fields.areaId')"
          name="areaId"
          data-field="areaId"
        >
          <ReferenceCascader
            v-model:value="formData.areaId"
            table="admin_dept"
            :placeholder="
              $t('ui.formRules.selectRequired', [
                $t('gencheck.generated.gen_control_matrix.fields.areaId'),
              ])
            "
          />
        </a-form-item>
        <a-form-item
          :label="$t('gencheck.generated.gen_control_matrix.fields.photo')"
          name="photo"
          data-field="photo"
        >
          <AttachmentUpload
            v-model:value="formData.photo"
            :previews="previews.photo"
            kind="image"
            @uploading="trackUpload('photo', $event)"
          />
        </a-form-item>
        <a-form-item
          :label="$t('gencheck.generated.gen_control_matrix.fields.photos')"
          name="photos"
          data-field="photos"
        >
          <AttachmentUpload
            v-model:value="formData.photos"
            :previews="previews.photos"
            kind="image"
            multiple
            :limit="3"
            accept="image/*"
            @uploading="trackUpload('photos', $event)"
          />
        </a-form-item>
        <a-form-item
          :label="$t('gencheck.generated.gen_control_matrix.fields.fileId')"
          name="fileId"
          data-field="fileId"
        >
          <AttachmentUpload
            v-model:value="formData.fileId"
            :previews="previews.fileId"
            kind="file"
            @uploading="trackUpload('fileId', $event)"
          />
        </a-form-item>
        <a-form-item
          :label="$t('gencheck.generated.gen_control_matrix.fields.files')"
          name="files"
          data-field="files"
        >
          <AttachmentUpload
            v-model:value="formData.files"
            :previews="previews.files"
            kind="file"
            multiple
            :limit="5"
            @uploading="trackUpload('files', $event)"
          />
        </a-form-item>
        <a-form-item
          :label="$t('gencheck.generated.gen_control_matrix.fields.payload')"
          name="payload"
          data-field="payload"
        >
          <a-textarea
            v-model:value="formData.payload"
            :placeholder="
              $t('ui.formRules.required', [
                $t('gencheck.generated.gen_control_matrix.fields.payload'),
              ])
            "
            :rows="6"
          />
        </a-form-item>
        <a-form-item
          :label="$t('gencheck.generated.gen_control_matrix.fields.phone')"
          name="phone"
          data-field="phone"
        >
          <a-input
            v-model:value="formData.phone"
            :maxlength="32"
            :placeholder="
              $t('ui.formRules.required', [
                $t('gencheck.generated.gen_control_matrix.fields.phone'),
              ])
            "
          />
        </a-form-item>
        <a-form-item
          :label="$t('gencheck.generated.gen_control_matrix.fields.email')"
          name="email"
          data-field="email"
        >
          <a-input
            v-model:value="formData.email"
            :maxlength="128"
            :placeholder="
              $t('ui.formRules.required', [
                $t('gencheck.generated.gen_control_matrix.fields.email'),
              ])
            "
          />
        </a-form-item>
        <a-form-item
          :label="$t('gencheck.generated.gen_control_matrix.fields.ip')"
          name="ip"
          data-field="ip"
        >
          <a-input
            v-model:value="formData.ip"
            :maxlength="64"
            :placeholder="
              $t('ui.formRules.required', [$t('gencheck.generated.gen_control_matrix.fields.ip')])
            "
          />
        </a-form-item>
        <a-form-item
          :label="$t('gencheck.generated.gen_control_matrix.fields.identityCard')"
          name="identityCard"
          data-field="identityCard"
        >
          <a-input
            v-model:value="formData.identityCard"
            :maxlength="32"
            :placeholder="
              $t('ui.formRules.required', [
                $t('gencheck.generated.gen_control_matrix.fields.identityCard'),
              ])
            "
          />
        </a-form-item>
        <a-form-item
          :label="$t('gencheck.generated.gen_control_matrix.fields.digits')"
          name="digits"
          data-field="digits"
        >
          <a-input
            v-model:value="formData.digits"
            :maxlength="32"
            :placeholder="
              $t('ui.formRules.required', [
                $t('gencheck.generated.gen_control_matrix.fields.digits'),
              ])
            "
          />
        </a-form-item>
        <a-form-item
          :label="$t('gencheck.generated.gen_control_matrix.fields.amount')"
          name="amount"
          data-field="amount"
        >
          <a-input
            v-model:value="formData.amount"
            :maxlength="64"
            :placeholder="
              $t('ui.formRules.required', [
                $t('gencheck.generated.gen_control_matrix.fields.amount'),
              ])
            "
          />
        </a-form-item>
        <a-form-item
          :label="$t('gencheck.generated.gen_control_matrix.fields.order')"
          name="order"
          data-field="order"
        >
          <a-input
            v-model:value="formData.order"
            :placeholder="
              $t('ui.formRules.required', [
                $t('gencheck.generated.gen_control_matrix.fields.order'),
              ])
            "
          />
        </a-form-item>
        <a-form-item
          :label="$t('gencheck.generated.gen_control_matrix.fields.keyword')"
          name="keyword"
          data-field="keyword"
        >
          <a-textarea
            v-model:value="formData.keyword"
            :maxlength="128"
            :placeholder="
              $t('ui.formRules.required', [
                $t('gencheck.generated.gen_control_matrix.fields.keyword'),
              ])
            "
            :rows="4"
          />
        </a-form-item>
        <a-form-item
          :label="$t('gencheck.generated.gen_control_matrix.fields.smallSwitch')"
          name="smallSwitch"
          data-field="smallSwitch"
        >
          <a-switch
            v-model:checked="formData.smallSwitch"
            :checked-value="1"
            :un-checked-value="0"
          />
        </a-form-item>
        <a-form-item
          :label="$t('gencheck.generated.gen_control_matrix.fields.version')"
          name="version"
          data-field="version"
        >
          <a-rate v-model:value="formData.version" :count="5" />
        </a-form-item>
        <a-form-item
          :label="$t('gencheck.generated.gen_control_matrix.fields.smallState')"
          name="smallState"
          data-field="smallState"
        >
          <DictSelect
            v-model:value="formData.smallState"
            type="sys_common_status"
            value-type="number"
            allow-clear
            :placeholder="
              $t('ui.formRules.selectRequired', [
                $t('gencheck.generated.gen_control_matrix.fields.smallState'),
              ])
            "
          />
        </a-form-item>
        <a-form-item
          :label="$t('gencheck.generated.gen_control_matrix.fields.intState')"
          name="intState"
          data-field="intState"
        >
          <DictSelect
            v-model:value="formData.intState"
            type="sys_common_status"
            value-type="number"
            allow-clear
            :placeholder="
              $t('ui.formRules.selectRequired', [
                $t('gencheck.generated.gen_control_matrix.fields.intState'),
              ])
            "
          />
        </a-form-item>
        <a-form-item
          :label="$t('gencheck.generated.gen_control_matrix.fields.textChoice')"
          name="textChoice"
          data-field="textChoice"
        >
          <DictRadio v-model:value="formData.textChoice" type="sys_common_status" />
        </a-form-item>
        <a-form-item
          :label="$t('gencheck.generated.gen_control_matrix.fields.smallChoice')"
          name="smallChoice"
          data-field="smallChoice"
        >
          <DictRadio
            v-model:value="formData.smallChoice"
            type="sys_common_status"
            value-type="number"
          />
        </a-form-item>
      </FormSection>
    </a-form>
  </FormDrawer>
</template>

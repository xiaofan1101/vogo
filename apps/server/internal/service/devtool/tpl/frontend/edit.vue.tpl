{{- $drawer := ge (len .EditColumns) 6 -}}
{{- $json := .HasEditor "Json" -}}
{{- $icon := .HasEditor "Icon" -}}
{{- $editor := .HasEditor "InputEditor" -}}
<!-- vogo:generated -->
<script lang="ts" setup>
import type { FormInstance } from 'ant-design-vue';

import type { {{.EntityName}}Api } from '#/api/{{.ModulePath}}/{{.ShortTable}}';

import { computed, ref, watch } from 'vue';
{{if $editor}}
import { VbenTiptap } from '@vben/plugins/tiptap';{{end}}

import { message } from 'ant-design-vue';

import {
  create{{.EntityName}}Api,
  get{{.EntityName}}DetailApi,{{if .HasEditor "PidTreeSelect"}}
  get{{.EntityName}}ListApi,{{end}}
  update{{.EntityName}}Api,
} from '#/api/{{.ModulePath}}/{{.ShortTable}}';{{if .HasEditAttachment}}
import AttachmentUpload from '#/components/attachment-upload.vue';{{end}}{{if .HasEditor "Color"}}
import ColorInput from '#/components/color-input.vue';{{end}}{{if .HasEditor "Checkbox"}}
import DictCheckbox from '#/components/dict-checkbox.vue';{{end}}{{if .HasEditor "Radio"}}
import DictRadio from '#/components/dict-radio.vue';{{end}}{{if .HasEditor "Select" "SelectMultiple"}}
import DictSelect from '#/components/dict-select.vue';{{end}}{{if $drawer}}
import FormDrawer from '#/components/form-drawer.vue';{{end}}{{if $icon}}
import FormIconPicker from '#/components/form-icon-picker.vue';{{end}}
import FormSection from '#/components/form-section.vue';{{if .EditManualOrder}}
import ManualOrderInput from '#/components/manual-order-input.vue';{{end}}{{if .HasEditor "PidTreeSelect"}}
import ParentTreeSelect from '#/components/parent-tree-select.vue';{{end}}{{if .HasEditor "Cascader"}}
import ReferenceCascader from '#/components/reference-cascader.vue';{{end}}{{if .HasEditor "TreeSelect" "Reference" "ReferenceMultiple"}}
import ReferenceSelect from '#/components/reference-select.vue';{{end}}{{if or $editor $icon}}
import { useFieldAccess } from '#/composables/use-field-access';{{end}}
import { $t } from '#/locales';{{if .HasEditor "DateTime"}}
import { createDatePickerPresets } from '#/utils/date-picker-presets';{{end}}{{if or .HasEditAttachment .HasWebRules}}
import { {{if .HasEditAttachment}}attachmentPreviews, {{end}}{{if .HasWebRules}}generatedFieldRule, {{end}}{{if $json}}parseJsonField, {{end}}} from '#/utils/generated-form';{{end}}
import { validateEditorForm } from '#/utils/validate-editor-form';

defineOptions({ name: '{{.EntityName}}Edit' });

const props = defineProps<{ recordId: null | string }>();
const emit = defineEmits<{ success: [] }>();
const open = defineModel<boolean>('open', { default: false });
{{if or $editor $icon}}const { canEdit } = useFieldAccess();
{{end}}
const loading = ref(false);
const formData = ref<{{.EntityName}}Api.EditParams{{range .EditColumns}}{{if eq .FormMode "Json"}} & { {{.TsName}}?: string }{{end}}{{end}}>({});
const formRef = ref<FormInstance>();{{if .HasEditAttachment}}
const previews = ref<Record<string, Record<string, string>>>({});
const uploading = ref(new Set<string>());

function trackUpload(field: string, active: boolean) {
  if (active) uploading.value.add(field);
  else uploading.value.delete(field);
}{{end}}
let openCount = 0;

const rules = computed(() => ({ {{- range .EditColumns}}{{if or .Required .WebRule}}
  {{.TsName}}: [{{if .Required}}
    { required: true, message: $t('ui.formRules.required', [$t('{{webFieldKey $ .}}')]) },{{end}}{{if .WebRule}}
    generatedFieldRule('{{.WebRule}}', $t('{{if eq .WebRule "color"}}core.colorInput.invalid{{else}}{{$.WebRuleKey .}}{{end}}')),{{end}}
  ],{{end}}{{end}}
}));

// 详情和保存请求按打开次数隔离，迟到的响应不能覆盖新记录。
watch([open, () => props.recordId], ([visible, id]) => {
  openCount += 1;
  loading.value = false;{{if .HasEditAttachment}}
  previews.value = {};
  uploading.value.clear();{{end}}
  if (!visible) return;
  formRef.value?.clearValidate();
  if (id) {
    void loadRecord(id, openCount);
  } else {
    formData.value = {{newFormDefaults .EditColumns}};
  }
}, { immediate: true });

async function loadRecord(id: string, opened: number) {
  formData.value = {};
  loading.value = true;
  try {
    const {{if .HasEditAttachment}}{ {{range .EditColumns}}{{if .IsAttachment}}{{.TsName}}{{.DetailURLSuffix}}, {{end}}{{end}}...record }{{else}}record{{end}} = await get{{.EntityName}}DetailApi(id);
    if (opened !== openCount) return;{{if .HasEditAttachment}}
    previews.value = { {{- range .EditColumns}}{{if .IsAttachment}}
      {{.TsName}}: attachmentPreviews(record.{{.TsName}}, {{.TsName}}{{.DetailURLSuffix}}),{{end}}{{end}}
    };{{end}}
    formData.value = {
      ...record,
      id,{{range .EditColumns}}{{if eq .FormMode "Json"}}
      {{.TsName}}: JSON.stringify(record.{{.TsName}}, null, 2),{{end}}{{end}}
    };
  } catch {
    if (opened === openCount) open.value = false;
  } finally {
    if (opened === openCount) loading.value = false;
  }
}

async function handleSubmit() {
  if (!open.value || loading.value{{if .HasEditAttachment}} || uploading.value.size > 0{{end}}) return;
  const opened = openCount;
  loading.value = true;
  try {
    if (!(await validateEditorForm(formRef.value)) || opened !== openCount{{if .HasEditAttachment}} || uploading.value.size > 0{{end}}) return;
    const { id: recordId, ...fields } = {{if $json}}{
      ...formData.value,{{range .EditColumns}}{{if eq .FormMode "Json"}}
      {{.TsName}}: parseJsonField(formData.value.{{.TsName}}),{{end}}{{end}}
    }{{else}}formData.value{{end}};
    await (recordId ? update{{.EntityName}}Api({ ...fields, id: recordId }) : create{{.EntityName}}Api(fields));
    message.success($t('ui.actionMessage.operationSuccess'));
    if (opened === openCount) open.value = false;
    emit('success');
  } finally {
    if (opened === openCount) loading.value = false;
  }
}
</script>

<template>
  {{if $drawer}}<FormDrawer{{else}}<a-modal centered destroy-on-close{{end}} v-model:open="open" :title="recordId ? $t('ui.actionTitle.edit', [$t('{{webTitleKey .}}')]) : $t('ui.actionTitle.create', [$t('{{webTitleKey .}}')])" :confirm-loading="loading"{{if .HasEditAttachment}}{{if $drawer}} :ok-disabled="uploading.size > 0"{{else}} :ok-button-props="{ disabled: uploading.size > 0 }"{{end}}{{end}}{{if ge .GridCols 3}} width="min(100vw, {{if eq .GridCols 4}}1280{{else}}1024{{end}}px)"{{else if and (not $drawer) (eq .GridCols 2)}} width="min(100vw, 680px)"{{end}} @ok="handleSubmit">
    <a-form v-if="!recordId || formData.id" ref="formRef" :model="formData" :rules="rules" layout="vertical" scroll-to-first-error>
      <FormSection :columns="{{.GridCols}}">{{range .EditColumns}}{{if eq .Name "sort"}}
        <ManualOrderInput v-model:value="formData.sort"{{.NumberBounds}}{{if .Props.placeholder}} :placeholder="{{.WebPlaceholder $}}"{{end}}{{if .Props.disabled}} disabled{{end}}{{if gt .FormGridSpan 0}} :span="{{.FormGridSpan}}"{{end}} />{{else}}
        <a-form-item{{if gt .FormGridSpan 1}} style="--form-span: {{.FormGridSpan}}"{{end}} :label="$t('{{webFieldKey $ .}}')" name="{{.TsName}}" data-field="{{.TsName}}">
          {{- $disabled := .Props.disabled -}}
          {{if eq .FormMode "Input"}}
          <a-input v-model:value="formData.{{.TsName}}"{{if $disabled}} disabled{{end}}{{if gt .Length 0}} :maxlength="{{.Length}}"{{end}} :placeholder="{{.WebPlaceholder $}}" />{{else if or (eq .FormMode "InputNumber") (eq .FormMode "InputDecimal")}}
          <a-input-number v-model:value="formData.{{.TsName}}"{{if $disabled}} disabled{{end}}{{if eq .WebType "string"}} string-mode{{end}}{{.NumberBounds}} :precision="{{if eq .FormMode "InputDecimal"}}{{.Props.precision}}{{else}}0{{end}}" class="w-full" :placeholder="{{.WebPlaceholder $}}" />{{else if or (eq .FormMode "InputTextarea") (eq .FormMode "Json")}}
          <a-textarea v-model:value="formData.{{.TsName}}"{{if $disabled}} disabled{{end}}{{if gt .Length 0}} :maxlength="{{.Length}}"{{end}} :placeholder="{{.WebPlaceholder $}}" :rows="{{if eq .FormMode "Json"}}6{{else if .Props.rows}}{{.Props.rows}}{{else}}4{{end}}" />{{else if eq .FormMode "InputEditor"}}
          <VbenTiptap v-model="formData.{{.TsName}}" :editable="{{if $disabled}}false{{else}}canEdit('{{.TsName}}'){{end}}" :placeholder="{{.WebPlaceholder $}}" />{{else if eq .FormMode "Icon"}}
          <FormIconPicker v-if="{{if $disabled}}false{{else}}canEdit('{{.TsName}}'){{end}}" v-model="formData.{{.TsName}}" :placeholder="{{.WebPlaceholder $}}" />
          <a-input v-else :value="formData.{{.TsName}}" disabled />{{else if eq .FormMode "Color"}}
          <ColorInput v-model:value="formData.{{.TsName}}"{{if $disabled}} disabled{{end}} :placeholder="{{.WebPlaceholder $}}" />{{else if or (eq .FormMode "Select") (eq .FormMode "SelectMultiple")}}
          <DictSelect v-model:value="formData.{{.TsName}}" type="{{.DictType}}"{{if $disabled}} disabled{{end}}{{if .IsArray}} mode="multiple"{{else if eq .WebType "number"}} value-type="number"{{end}} allow-clear :placeholder="{{.WebPlaceholder $}}" />{{else if eq .FormMode "Radio"}}
          <DictRadio v-model:value="formData.{{.TsName}}" type="{{.DictType}}"{{if $disabled}} disabled{{end}}{{if eq .WebType "number"}} value-type="number"{{end}} />{{else if eq .FormMode "Checkbox"}}
          <DictCheckbox v-model:value="formData.{{.TsName}}" type="{{.DictType}}"{{if $disabled}} disabled{{end}} />{{else if eq .FormMode "Switch"}}
          <a-switch v-model:checked="formData.{{.TsName}}"{{if $disabled}} disabled{{end}}{{if switchOn .}} :checked-value="{{switchOn .}}" :un-checked-value="{{switchOff .}}"{{end}} />{{else if eq .FormMode "Rate"}}
          <a-rate v-model:value="formData.{{.TsName}}"{{if $disabled}} disabled{{end}} :count="{{.Props.count}}" />{{else if eq .FormMode "Date"}}
          <a-date-picker v-model:value="formData.{{.TsName}}"{{if $disabled}} disabled{{end}} :placeholder="{{.WebPlaceholder $}}" value-format="YYYY-MM-DD" class="w-full" />{{else if eq .FormMode "DateTime"}}
          <a-date-picker v-model:value="formData.{{.TsName}}"{{if $disabled}} disabled{{end}} :placeholder="{{.WebPlaceholder $}}" value-format="YYYY-MM-DDTHH:mm:ssZ" :presets="createDatePickerPresets()" show-time class="w-full" />{{else if or (eq .FormMode "Reference") (eq .FormMode "ReferenceMultiple") (eq .FormMode "TreeSelect")}}
          <ReferenceSelect v-model:value="formData.{{.TsName}}" table="{{.RefTable}}"{{if $disabled}} disabled{{end}}{{if .IsArray}} mode="multiple"{{end}}{{if eq .FormMode "TreeSelect"}} tree{{end}} :placeholder="{{.WebPlaceholder $}}" />{{else if eq .FormMode "PidTreeSelect"}}
          <ParentTreeSelect v-model:value="formData.{{.TsName}}" :load="get{{$.EntityName}}ListApi" title-key="{{$.TreeTitle.TsName}}" :exclude-id="recordId"{{if $disabled}} disabled{{end}} :placeholder="{{.WebPlaceholder $}}" />{{else if eq .FormMode "Cascader"}}
          <ReferenceCascader v-model:value="formData.{{.TsName}}" table="{{.RefTable}}"{{if $disabled}} disabled{{end}} :placeholder="{{.WebPlaceholder $}}" />{{else if .IsAttachment}}
          <AttachmentUpload v-model:value="formData.{{.TsName}}" :previews="previews.{{.TsName}}" kind="{{.UploadKind}}"{{if $disabled}} disabled{{end}}{{if .IsArray}} multiple :limit="{{.ArrayLimit}}"{{end}}{{if .Props.accept}} accept="{{.Props.accept}}"{{end}} @uploading="trackUpload('{{.TsName}}', $event)" />{{end}}
        </a-form-item>{{end}}{{end}}
      </FormSection>
    </a-form>
  {{if $drawer}}</FormDrawer>{{else}}</a-modal>{{end}}
</template>

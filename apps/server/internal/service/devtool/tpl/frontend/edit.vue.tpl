{{- $drawer := ge (len .EditColumns) 6 -}}
<!-- vogo:generated -->
<script lang="ts" setup>
import type { {{.EntityName}}Api } from '#/api/{{.ModulePath}}/{{.ShortTable}}';

{{if .EditManualOrder}}import ManualOrderInput from '#/components/manual-order-input.vue';{{end}}
import { computed, ref, watch } from 'vue';

import { message } from 'ant-design-vue';

import {
  edit{{.EntityName}}Api,
  get{{.EntityName}}DetailApi,
} from '#/api/{{.ModulePath}}/{{.ShortTable}}';
{{if $drawer}}import FormDrawer from '#/components/form-drawer.vue';
{{end}}import FormSection from '#/components/form-section.vue';
import { $t } from '#/locales';
import { validateEditorForm } from '#/utils/validate-editor-form';

defineOptions({ name: '{{.EntityName}}Edit' });

const props = defineProps<{ recordId: null | string }>();
const emit = defineEmits<{ success: [] }>();
const open = defineModel<boolean>('open', { default: false });

const loading = ref(false);
const formData = ref<{{.EntityName}}Api.EditParams>({});
const formRef = ref();
// 每次打开表单加一：取数回来时表单已经换成别的记录，就丢弃这次结果，不能把上一条的数据和 id 填进来。
let openCount = 0;

// 写成 computed：切换语言后提示文字跟着更新。
const rules = computed(() => ({ {{range .EditColumns}}{{if .Required}}
  {{.TsName}}: [{ required: true, message: $t('ui.formRules.required', [$t('{{webFieldKey $ .}}')]) }],{{end}}{{end}}
}));

watch(open, (val) => {
  if (!val) {
    return;
  }
  openCount += 1;
  loading.value = false;
  if (props.recordId) {
    loadRecord(props.recordId, openCount);
  } else {
    formData.value = {{newFormDefaults .EditColumns}};
  }
});

// 编辑时按 id 取完整数据作初值：列表行只有进列表的字段，不在列表里的字段会是空的，保存时被提交成空值。
// 取数期间提交按钮处于加载状态；取不到就关闭表单，不能拿空表单提交（没有 id 会新增一条）。
async function loadRecord(id: string, opened: number) {
  formData.value = {};
  loading.value = true;
  try {
    const record = await get{{.EntityName}}DetailApi(id);
    if (opened === openCount) {
      formData.value = record;
    }
  } catch {
    if (opened === openCount) {
      open.value = false;
    }
  } finally {
    if (opened === openCount) {
      loading.value = false;
    }
  }
}

async function handleSubmit() {
  if (!(await validateEditorForm(formRef.value))) return;
  loading.value = true;
  try {
    await edit{{.EntityName}}Api(formData.value);
    message.success($t('ui.actionMessage.operationSuccess'));
    open.value = false;
    emit('success');
  } finally {
    loading.value = false;
  }
}
</script>

<template>
  {{if $drawer}}<FormDrawer{{else}}<a-modal centered{{end}} v-model:open="open" :title="recordId ? $t('ui.actionTitle.edit', [$t('{{webTitleKey .}}')]) : $t('ui.actionTitle.create', [$t('{{webTitleKey .}}')])" :confirm-loading="loading" @ok="handleSubmit">
    <a-form ref="formRef" :model="formData" :rules="rules" layout="vertical" scroll-to-first-error>
      <FormSection>{{range .EditColumns}}{{if eq .Name "sort"}}
        <ManualOrderInput v-model:value="formData.sort" />{{else}}
        <a-form-item{{if or (eq .FormGridSpan 2) (eq .FormMode "InputTextarea") (eq .FormMode "InputEditor") (eq .FormMode "TimeRange") (eq .FormMode "DateRange")}} class="field-wide"{{end}} :label="$t('{{webFieldKey $ .}}')" name="{{.TsName}}">{{if eq .FormMode "Input"}}
          <a-input v-model:value="formData.{{.TsName}}" :placeholder="$t('ui.formRules.required', [$t('{{webFieldKey $ .}}')])" />{{else if eq .FormMode "InputNumber"}}
          <a-input-number v-model:value="formData.{{.TsName}}" style="width: 100%" :placeholder="$t('ui.formRules.required', [$t('{{webFieldKey $ .}}')])" />{{else if eq .FormMode "InputTextarea"}}
          <a-textarea v-model:value="formData.{{.TsName}}" :placeholder="$t('ui.formRules.required', [$t('{{webFieldKey $ .}}')])" :rows="4" />{{else if eq .FormMode "InputEditor"}}
          <a-textarea v-model:value="formData.{{.TsName}}" :placeholder="$t('ui.formRules.required', [$t('{{webFieldKey $ .}}')])" :rows="6" />{{else if eq .FormMode "Select"}}
          <a-select v-model:value="formData.{{.TsName}}" :placeholder="$t('ui.formRules.selectRequired', [$t('{{webFieldKey $ .}}')])">
          </a-select>{{else if eq .FormMode "SelectMultiple"}}
          <a-select v-model:value="formData.{{.TsName}}" mode="multiple" :placeholder="$t('ui.formRules.selectRequired', [$t('{{webFieldKey $ .}}')])">
          </a-select>{{else if eq .FormMode "Radio"}}
          <a-radio-group v-model:value="formData.{{.TsName}}">
          </a-radio-group>{{else if eq .FormMode "Checkbox"}}
          <a-checkbox-group v-model:value="formData.{{.TsName}}">
          </a-checkbox-group>{{else if eq .FormMode "Switch"}}
          <a-switch v-model:checked="formData.{{.TsName}}"{{if switchOn .}} :checked-value="{{switchOn .}}" :un-checked-value="{{switchOff .}}"{{end}} />{{else if eq .FormMode "Date"}}
          <a-date-picker v-model:value="formData.{{.TsName}}" style="width: 100%" />{{else if eq .FormMode "DateRange"}}
          <a-range-picker v-model:value="formData.{{.TsName}}" style="width: 100%" />{{else if eq .FormMode "Time"}}
          <a-date-picker v-model:value="formData.{{.TsName}}" show-time style="width: 100%" />{{else if eq .FormMode "TimeRange"}}
          <a-range-picker v-model:value="formData.{{.TsName}}" show-time style="width: 100%" />{{else if eq .FormMode "TreeSelect"}}
          <a-tree-select v-model:value="formData.{{.TsName}}" :placeholder="$t('ui.formRules.selectRequired', [$t('{{webFieldKey $ .}}')])" style="width: 100%" />{{else if eq .FormMode "PidTreeSelect"}}
          <a-tree-select v-model:value="formData.{{.TsName}}" :placeholder="$t('ui.formRules.selectRequired', [$t('{{webFieldKey $ .}}')])" style="width: 100%" />{{else if eq .FormMode "Cascader"}}
          <a-cascader v-model:value="formData.{{.TsName}}" :placeholder="$t('ui.formRules.selectRequired', [$t('{{webFieldKey $ .}}')])" style="width: 100%" />{{else if eq .FormMode "UploadImage"}}
          <a-upload v-model:file-list="formData.{{.TsName}}" list-type="picture-card" :max-count="1">
            <div>{{vueText "ui.placeholder.upload"}}</div>
          </a-upload>{{else if eq .FormMode "UploadImages"}}
          <a-upload v-model:file-list="formData.{{.TsName}}" list-type="picture-card">
            <div>{{vueText "ui.placeholder.upload"}}</div>
          </a-upload>{{else if eq .FormMode "UploadFile"}}
          <a-upload v-model:file-list="formData.{{.TsName}}">
            <a-button>{{vueText "ui.placeholder.upload"}}</a-button>
          </a-upload>{{else if eq .FormMode "UploadFiles"}}
          <a-upload v-model:file-list="formData.{{.TsName}}">
            <a-button>{{vueText "ui.placeholder.upload"}}</a-button>
          </a-upload>{{else if eq .FormMode "Rate"}}
          <a-rate v-model:value="formData.{{.TsName}}" />{{else}}
          <a-input v-model:value="formData.{{.TsName}}" :placeholder="$t('ui.formRules.required', [$t('{{webFieldKey $ .}}')])" />{{end}}
        </a-form-item>
        {{end}}{{end}}
      </FormSection>
    </a-form>
  {{if $drawer}}</FormDrawer>{{else}}</a-modal>{{end}}
</template>

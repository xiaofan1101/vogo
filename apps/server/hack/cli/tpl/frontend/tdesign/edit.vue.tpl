<script lang="ts" setup>
import { ref, watch } from 'vue';
import { MessagePlugin } from 'tdesign-vue-next';
import type { FormRules } from 'tdesign-vue-next';
import { edit{{.EntityName}}Api } from '#/api/{{.ModulePath}}/{{.ShortTable}}';
import type { {{$.EntityName}}Api } from '#/api/{{.ModulePath}}/{{.ShortTable}}';

defineOptions({ name: '{{.EntityName}}Edit' });

const props = defineProps<{ visible: boolean; record: {{$.EntityName}}Api.Item | null }>();
const emit = defineEmits<{ 'update:visible': [value: boolean]; success: [] }>();

const loading = ref(false);
const formData = ref<{{$.EntityName}}Api.EditParams>({});
const formRef = ref();

const rules: FormRules = { {{range .EditColumns}}{{if .Required}}
  {{.TsName}}: [{ required: true, message: '请输入{{.Dc}}' }],{{end}}{{end}}
};

watch(() => props.visible, (val) => {
  if (val) {
    formData.value = props.record ? { ...props.record } : {};
  }
});

async function handleSubmit() {
  loading.value = true;
  try {
    if (formRef.value) {
      const valid = await formRef.value.validate();
      if (valid !== true) return;
    }
    await edit{{.EntityName}}Api(formData.value);
    MessagePlugin.success(props.record ? '编辑成功' : '新增成功');
    emit('update:visible', false);
    emit('success');
  } finally {
    loading.value = false;
  }
}
</script>

<template>
  <t-dialog :visible="visible" :header="record ? '编辑{{.Comment}}' : '新增{{.Comment}}'" :confirm-loading="loading" @confirm="handleSubmit" @close="emit('update:visible', false)">
    <t-form ref="formRef" :data="formData" :rules="rules" label-width="100px">
      <t-row :gutter="[16, 0]">{{range .EditColumns}}
        <t-col :span="{{if eq .FormGridSpan 2}}12{{else}}6{{end}}">
          <t-form-item label="{{.Dc}}" name="{{.TsName}}">{{if eq .FormMode "Input"}}
            <t-input v-model="formData.{{.TsName}}" placeholder="请输入{{.Dc}}" />{{else if eq .FormMode "InputNumber"}}
            <t-input-number v-model="formData.{{.TsName}}" style="width: 100%" placeholder="请输入{{.Dc}}" />{{else if eq .FormMode "InputTextarea"}}
            <t-textarea v-model="formData.{{.TsName}}" placeholder="请输入{{.Dc}}" :autosize="{ minRows: 4 }" />{{else if eq .FormMode "InputEditor"}}
            <t-textarea v-model="formData.{{.TsName}}" placeholder="请输入{{.Dc}}" :autosize="{ minRows: 6 }" />{{else if eq .FormMode "Select"}}
            <t-select v-model="formData.{{.TsName}}" placeholder="请选择{{.Dc}}" />{{else if eq .FormMode "SelectMultiple"}}
            <t-select v-model="formData.{{.TsName}}" multiple placeholder="请选择{{.Dc}}" />{{else if eq .FormMode "Radio"}}
            <t-radio-group v-model="formData.{{.TsName}}">
            </t-radio-group>{{else if eq .FormMode "Checkbox"}}
            <t-checkbox-group v-model="formData.{{.TsName}}">
            </t-checkbox-group>{{else if eq .FormMode "Switch"}}
            <t-switch v-model="formData.{{.TsName}}" />{{else if eq .FormMode "Date"}}
            <t-date-picker v-model="formData.{{.TsName}}" style="width: 100%" />{{else if eq .FormMode "DateRange"}}
            <t-date-range-picker v-model="formData.{{.TsName}}" style="width: 100%" />{{else if eq .FormMode "Time"}}
            <t-date-picker v-model="formData.{{.TsName}}" enable-time-picker style="width: 100%" />{{else if eq .FormMode "TimeRange"}}
            <t-date-range-picker v-model="formData.{{.TsName}}" enable-time-picker style="width: 100%" />{{else if eq .FormMode "TreeSelect"}}
            <t-tree-select v-model="formData.{{.TsName}}" placeholder="请选择{{.Dc}}" style="width: 100%" />{{else if eq .FormMode "PidTreeSelect"}}
            <t-tree-select v-model="formData.{{.TsName}}" placeholder="请选择{{.Dc}}" style="width: 100%" />{{else if eq .FormMode "Cascader"}}
            <t-cascader v-model="formData.{{.TsName}}" placeholder="请选择{{.Dc}}" style="width: 100%" />{{else if eq .FormMode "UploadImage"}}
            <t-upload theme="image" :max="1" />{{else if eq .FormMode "UploadImages"}}
            <t-upload theme="image" />{{else if eq .FormMode "UploadFile"}}
            <t-upload theme="file" />{{else if eq .FormMode "UploadFiles"}}
            <t-upload theme="file-flow" />{{else if eq .FormMode "Rate"}}
            <t-rate v-model="formData.{{.TsName}}" />{{else}}
            <t-input v-model="formData.{{.TsName}}" placeholder="请输入{{.Dc}}" />{{end}}
          </t-form-item>
        </t-col>{{end}}
      </t-row>
    </t-form>
  </t-dialog>
</template>

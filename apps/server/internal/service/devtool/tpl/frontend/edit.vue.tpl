<!-- vogo:generated -->
<script lang="ts" setup>
import { ref, watch, reactive } from 'vue';
import { message } from 'ant-design-vue';
import { edit{{.EntityName}}Api } from '#/api/{{.ModulePath}}/{{.ShortTable}}';
import type { {{$.EntityName}}Api } from '#/api/{{.ModulePath}}/{{.ShortTable}}';

defineOptions({ name: '{{.EntityName}}Edit' });

const props = defineProps<{ visible: boolean; record: {{$.EntityName}}Api.Item | null }>();
const emit = defineEmits<{ 'update:visible': [value: boolean]; success: [] }>();

const loading = ref(false);
const formData = ref<{{$.EntityName}}Api.EditParams>({});
const formRef = ref();

const rules = reactive({ {{range .EditColumns}}{{if .Required}}
  {{.TsName}}: [{ required: true, message: '请输入{{.Dc}}' }],{{end}}{{end}}
});

watch(() => props.visible, (val) => {
  if (val) {
    formData.value = props.record ? { ...props.record } : {};
  }
});

async function handleSubmit() {
  loading.value = true;
  try {
    if (formRef.value) {
      await formRef.value.validate();
    }
    await edit{{.EntityName}}Api(formData.value);
    message.success(props.record ? '编辑成功' : '新增成功');
    emit('update:visible', false);
    emit('success');
  } finally {
    loading.value = false;
  }
}
</script>

<template>
  <a-modal :open="visible" :title="record ? '编辑{{.Comment}}' : '新增{{.Comment}}'" :confirm-loading="loading" @ok="handleSubmit" @cancel="emit('update:visible', false)">
    <a-form ref="formRef" :model="formData" :rules="rules" layout="vertical">
      <a-row :gutter="16">{{range .EditColumns}}
        <a-col :span="{{if eq .FormGridSpan 2}}24{{else}}12{{end}}">
          <a-form-item label="{{.Dc}}" name="{{.TsName}}">{{if eq .FormMode "Input"}}
            <a-input v-model:value="formData.{{.TsName}}" placeholder="请输入{{.Dc}}" />{{else if eq .FormMode "InputNumber"}}
            <a-input-number v-model:value="formData.{{.TsName}}" style="width: 100%" placeholder="请输入{{.Dc}}" />{{else if eq .FormMode "InputTextarea"}}
            <a-textarea v-model:value="formData.{{.TsName}}" placeholder="请输入{{.Dc}}" :rows="4" />{{else if eq .FormMode "InputEditor"}}
            <a-textarea v-model:value="formData.{{.TsName}}" placeholder="请输入{{.Dc}}" :rows="6" />{{else if eq .FormMode "Select"}}
            <a-select v-model:value="formData.{{.TsName}}" placeholder="请选择{{.Dc}}">
            </a-select>{{else if eq .FormMode "SelectMultiple"}}
            <a-select v-model:value="formData.{{.TsName}}" mode="multiple" placeholder="请选择{{.Dc}}">
            </a-select>{{else if eq .FormMode "Radio"}}
            <a-radio-group v-model:value="formData.{{.TsName}}">
            </a-radio-group>{{else if eq .FormMode "Checkbox"}}
            <a-checkbox-group v-model:value="formData.{{.TsName}}">
            </a-checkbox-group>{{else if eq .FormMode "Switch"}}
            <a-switch v-model:checked="formData.{{.TsName}}" />{{else if eq .FormMode "Date"}}
            <a-date-picker v-model:value="formData.{{.TsName}}" style="width: 100%" />{{else if eq .FormMode "DateRange"}}
            <a-range-picker v-model:value="formData.{{.TsName}}" style="width: 100%" />{{else if eq .FormMode "Time"}}
            <a-date-picker v-model:value="formData.{{.TsName}}" show-time style="width: 100%" />{{else if eq .FormMode "TimeRange"}}
            <a-range-picker v-model:value="formData.{{.TsName}}" show-time style="width: 100%" />{{else if eq .FormMode "TreeSelect"}}
            <a-tree-select v-model:value="formData.{{.TsName}}" placeholder="请选择{{.Dc}}" style="width: 100%" />{{else if eq .FormMode "PidTreeSelect"}}
            <a-tree-select v-model:value="formData.{{.TsName}}" placeholder="请选择{{.Dc}}" style="width: 100%" />{{else if eq .FormMode "Cascader"}}
            <a-cascader v-model:value="formData.{{.TsName}}" placeholder="请选择{{.Dc}}" style="width: 100%" />{{else if eq .FormMode "UploadImage"}}
            <a-upload v-model:file-list="formData.{{.TsName}}" list-type="picture-card" :max-count="1">
              <div>上传</div>
            </a-upload>{{else if eq .FormMode "UploadImages"}}
            <a-upload v-model:file-list="formData.{{.TsName}}" list-type="picture-card">
              <div>上传</div>
            </a-upload>{{else if eq .FormMode "UploadFile"}}
            <a-upload v-model:file-list="formData.{{.TsName}}">
              <a-button>上传文件</a-button>
            </a-upload>{{else if eq .FormMode "UploadFiles"}}
            <a-upload v-model:file-list="formData.{{.TsName}}">
              <a-button>上传文件</a-button>
            </a-upload>{{else if eq .FormMode "Rate"}}
            <a-rate v-model:value="formData.{{.TsName}}" />{{else}}
            <a-input v-model:value="formData.{{.TsName}}" placeholder="请输入{{.Dc}}" />{{end}}
          </a-form-item>
        </a-col>{{end}}
      </a-row>
    </a-form>
  </a-modal>
</template>

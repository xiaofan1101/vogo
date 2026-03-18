<script lang="ts" setup>
import { ref, watch } from 'vue';
import { useMessage } from 'naive-ui';
import type { FormRules } from 'naive-ui';
import { edit{{.EntityName}}Api } from '#/api/{{.ModulePath}}/{{.ShortTable}}';
import type { {{$.EntityName}}Api } from '#/api/{{.ModulePath}}/{{.ShortTable}}';

defineOptions({ name: '{{.EntityName}}Edit' });

const props = defineProps<{ visible: boolean; record: {{$.EntityName}}Api.Item | null }>();
const emit = defineEmits<{ 'update:visible': [value: boolean]; success: [] }>();

const message = useMessage();
const loading = ref(false);
const formData = ref<{{$.EntityName}}Api.EditParams>({});
const formRef = ref();

const rules: FormRules = { {{range .EditColumns}}{{if .Required}}
  {{.TsName}}: { required: true, message: '请输入{{.Dc}}', trigger: 'blur' },{{end}}{{end}}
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
  <n-modal :show="visible" preset="dialog" :title="record ? '编辑{{.Comment}}' : '新增{{.Comment}}'" :loading="loading" positive-text="确定" negative-text="取消" @positive-click="handleSubmit" @negative-click="emit('update:visible', false)" @close="emit('update:visible', false)">
    <n-form ref="formRef" :model="formData" :rules="rules" label-placement="left" label-width="100">
      <n-grid :cols="2" :x-gap="16">{{range .EditColumns}}
        <n-gi :span="{{.FormGridSpan}}">
          <n-form-item label="{{.Dc}}" path="{{.TsName}}">{{if eq .FormMode "Input"}}
            <n-input v-model:value="formData.{{.TsName}}" placeholder="请输入{{.Dc}}" />{{else if eq .FormMode "InputNumber"}}
            <n-input-number v-model:value="formData.{{.TsName}}" style="width: 100%" placeholder="请输入{{.Dc}}" />{{else if eq .FormMode "InputTextarea"}}
            <n-input v-model:value="formData.{{.TsName}}" type="textarea" placeholder="请输入{{.Dc}}" :rows="4" />{{else if eq .FormMode "InputEditor"}}
            <n-input v-model:value="formData.{{.TsName}}" type="textarea" placeholder="请输入{{.Dc}}" :rows="6" />{{else if eq .FormMode "Select"}}
            <n-select v-model:value="formData.{{.TsName}}" placeholder="请选择{{.Dc}}" />{{else if eq .FormMode "SelectMultiple"}}
            <n-select v-model:value="formData.{{.TsName}}" multiple placeholder="请选择{{.Dc}}" />{{else if eq .FormMode "Radio"}}
            <n-radio-group v-model:value="formData.{{.TsName}}">
            </n-radio-group>{{else if eq .FormMode "Checkbox"}}
            <n-checkbox-group v-model:value="formData.{{.TsName}}">
            </n-checkbox-group>{{else if eq .FormMode "Switch"}}
            <n-switch v-model:value="formData.{{.TsName}}" />{{else if eq .FormMode "Date"}}
            <n-date-picker v-model:value="formData.{{.TsName}}" type="date" style="width: 100%" />{{else if eq .FormMode "DateRange"}}
            <n-date-picker v-model:value="formData.{{.TsName}}" type="daterange" style="width: 100%" />{{else if eq .FormMode "Time"}}
            <n-date-picker v-model:value="formData.{{.TsName}}" type="datetime" style="width: 100%" />{{else if eq .FormMode "TimeRange"}}
            <n-date-picker v-model:value="formData.{{.TsName}}" type="datetimerange" style="width: 100%" />{{else if eq .FormMode "TreeSelect"}}
            <n-tree-select v-model:value="formData.{{.TsName}}" placeholder="请选择{{.Dc}}" style="width: 100%" />{{else if eq .FormMode "PidTreeSelect"}}
            <n-tree-select v-model:value="formData.{{.TsName}}" placeholder="请选择{{.Dc}}" style="width: 100%" />{{else if eq .FormMode "Cascader"}}
            <n-cascader v-model:value="formData.{{.TsName}}" placeholder="请选择{{.Dc}}" style="width: 100%" />{{else if eq .FormMode "UploadImage"}}
            <n-upload list-type="image-card" :max="1">
              上传
            </n-upload>{{else if eq .FormMode "UploadImages"}}
            <n-upload list-type="image-card">
              上传
            </n-upload>{{else if eq .FormMode "UploadFile"}}
            <n-upload>
              <n-button>上传文件</n-button>
            </n-upload>{{else if eq .FormMode "UploadFiles"}}
            <n-upload>
              <n-button>上传文件</n-button>
            </n-upload>{{else if eq .FormMode "Rate"}}
            <n-rate v-model:value="formData.{{.TsName}}" />{{else}}
            <n-input v-model:value="formData.{{.TsName}}" placeholder="请输入{{.Dc}}" />{{end}}
          </n-form-item>
        </n-gi>{{end}}
      </n-grid>
    </n-form>
  </n-modal>
</template>

<script lang="ts" setup>
import { ref, watch, reactive } from 'vue';
import { ElMessage } from 'element-plus';
import { edit{{.EntityName}}Api } from '#/api/{{.ModulePath}}/{{.ShortTable}}';
import type { {{$.EntityName}}Api } from '#/api/{{.ModulePath}}/{{.ShortTable}}';

defineOptions({ name: '{{.EntityName}}Edit' });

const props = defineProps<{ visible: boolean; record: {{$.EntityName}}Api.Item | null }>();
const emit = defineEmits<{ 'update:visible': [value: boolean]; success: [] }>();

const loading = ref(false);
const formData = ref<{{$.EntityName}}Api.EditParams>({});
const formRef = ref();

const rules = reactive({ {{range .EditColumns}}{{if .Required}}
  {{.TsName}}: [{ required: true, message: '请输入{{.Dc}}', trigger: 'blur' }],{{end}}{{end}}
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
    ElMessage.success(props.record ? '编辑成功' : '新增成功');
    emit('update:visible', false);
    emit('success');
  } finally {
    loading.value = false;
  }
}
</script>

<template>
  <el-dialog :model-value="visible" :title="record ? '编辑{{.Comment}}' : '新增{{.Comment}}'" @close="emit('update:visible', false)">
    <el-form ref="formRef" :model="formData" :rules="rules" label-width="100px">
      <el-row :gutter="16">{{range .EditColumns}}
        <el-col :span="{{if eq .FormGridSpan 2}}24{{else}}12{{end}}">
          <el-form-item label="{{.Dc}}" prop="{{.TsName}}">{{if eq .FormMode "Input"}}
            <el-input v-model="formData.{{.TsName}}" placeholder="请输入{{.Dc}}" />{{else if eq .FormMode "InputNumber"}}
            <el-input-number v-model="formData.{{.TsName}}" style="width: 100%" placeholder="请输入{{.Dc}}" />{{else if eq .FormMode "InputTextarea"}}
            <el-input v-model="formData.{{.TsName}}" type="textarea" placeholder="请输入{{.Dc}}" :rows="4" />{{else if eq .FormMode "InputEditor"}}
            <el-input v-model="formData.{{.TsName}}" type="textarea" placeholder="请输入{{.Dc}}" :rows="6" />{{else if eq .FormMode "Select"}}
            <el-select v-model="formData.{{.TsName}}" placeholder="请选择{{.Dc}}">
            </el-select>{{else if eq .FormMode "SelectMultiple"}}
            <el-select v-model="formData.{{.TsName}}" multiple placeholder="请选择{{.Dc}}">
            </el-select>{{else if eq .FormMode "Radio"}}
            <el-radio-group v-model="formData.{{.TsName}}">
            </el-radio-group>{{else if eq .FormMode "Checkbox"}}
            <el-checkbox-group v-model="formData.{{.TsName}}">
            </el-checkbox-group>{{else if eq .FormMode "Switch"}}
            <el-switch v-model="formData.{{.TsName}}" />{{else if eq .FormMode "Date"}}
            <el-date-picker v-model="formData.{{.TsName}}" type="date" style="width: 100%" />{{else if eq .FormMode "DateRange"}}
            <el-date-picker v-model="formData.{{.TsName}}" type="daterange" style="width: 100%" />{{else if eq .FormMode "Time"}}
            <el-date-picker v-model="formData.{{.TsName}}" type="datetime" style="width: 100%" />{{else if eq .FormMode "TimeRange"}}
            <el-date-picker v-model="formData.{{.TsName}}" type="datetimerange" style="width: 100%" />{{else if eq .FormMode "TreeSelect"}}
            <el-tree-select v-model="formData.{{.TsName}}" placeholder="请选择{{.Dc}}" style="width: 100%" />{{else if eq .FormMode "PidTreeSelect"}}
            <el-tree-select v-model="formData.{{.TsName}}" placeholder="请选择{{.Dc}}" style="width: 100%" />{{else if eq .FormMode "Cascader"}}
            <el-cascader v-model="formData.{{.TsName}}" placeholder="请选择{{.Dc}}" style="width: 100%" />{{else if eq .FormMode "UploadImage"}}
            <el-upload v-model:file-list="formData.{{.TsName}}" list-type="picture-card" :limit="1">
              <span>上传</span>
            </el-upload>{{else if eq .FormMode "UploadImages"}}
            <el-upload v-model:file-list="formData.{{.TsName}}" list-type="picture-card">
              <span>上传</span>
            </el-upload>{{else if eq .FormMode "UploadFile"}}
            <el-upload v-model:file-list="formData.{{.TsName}}">
              <el-button>上传文件</el-button>
            </el-upload>{{else if eq .FormMode "UploadFiles"}}
            <el-upload v-model:file-list="formData.{{.TsName}}">
              <el-button>上传文件</el-button>
            </el-upload>{{else if eq .FormMode "Rate"}}
            <el-rate v-model="formData.{{.TsName}}" />{{else}}
            <el-input v-model="formData.{{.TsName}}" placeholder="请输入{{.Dc}}" />{{end}}
          </el-form-item>
        </el-col>{{end}}
      </el-row>
    </el-form>
    <template #footer>
      <el-button @click="emit('update:visible', false)">取消</el-button>
      <el-button type="primary" :loading="loading" @click="handleSubmit">确定</el-button>
    </template>
  </el-dialog>
</template>

<script lang="ts" setup>
import { ref, watch } from 'vue';
import { message } from 'ant-design-vue';
import { edit{{.EntityName}}Api } from '#/api/{{.ModulePath}}/{{.ShortTable}}';
import type { {{.EntityName}}Api } from '#/api/{{.ModulePath}}/{{.ShortTable}}';

defineOptions({ name: '{{.EntityName}}Edit' });

const props = defineProps<{ visible: boolean; record: {{.EntityName}}Api.Item | null }>();
const emit = defineEmits<{ 'update:visible': [value: boolean]; success: [] }>();

const loading = ref(false);
const formData = ref<{{.EntityName}}Api.EditParams>({});

watch(() => props.visible, (val) => {
  if (val) {
    formData.value = props.record ? { ...props.record } : { status: 1 };
  }
});

async function handleSubmit() {
  loading.value = true;
  try {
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
    <a-form :model="formData" layout="vertical">{{range .BizColumns}}
      <a-form-item label="{{if .Comment}}{{.Comment}}{{else}}{{toPascal .Name}}{{end}}">{{if eq .TsType "number"}}
        <a-input-number v-model:value="formData.{{toCamel .Name}}" style="width: 100%" />{{else if eq .TsType "boolean"}}
        <a-switch v-model:checked="formData.{{toCamel .Name}}" />{{else}}
        <a-input v-model:value="formData.{{toCamel .Name}}" />{{end}}
      </a-form-item>{{end}}
      <a-form-item label="状态">
        <a-select v-model:value="formData.status">
          <a-select-option :value="1">启用</a-select-option>
          <a-select-option :value="2">禁用</a-select-option>
        </a-select>
      </a-form-item>
      <a-form-item label="备注">
        <a-textarea v-model:value="formData.remark" />
      </a-form-item>
    </a-form>
  </a-modal>
</template>

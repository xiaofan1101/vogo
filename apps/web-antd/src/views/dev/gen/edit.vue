<script lang="ts" setup>
import { nextTick, ref, watch } from 'vue';

import { editGenCodesApi, type GenApi } from '#/api/dev/gen';

import { message } from 'ant-design-vue';

defineOptions({ name: 'GenEdit' });

const props = defineProps<{
  record?: GenApi.CodesItem;
}>();

const emit = defineEmits<{
  success: [];
}>();

const open = defineModel<boolean>('open', { default: false });

const confirmLoading = ref(false);
const formRef = ref();
const formState = ref<GenApi.EditParams>({
  businessName: '',
  moduleName: '',
  tableName: '',
});

const rules = {
  businessName: [
    { message: '请输入业务名称', required: true, trigger: 'blur' },
  ],
  moduleName: [{ message: '请输入模块名称', required: true, trigger: 'blur' }],
  tableName: [{ message: '请输入表名', required: true, trigger: 'blur' }],
};

watch(open, async (val) => {
  if (val) {
    await nextTick();
    if (props.record) {
      formState.value = {
        businessName: props.record.businessName,
        genTemplate: props.record.genTemplate,
        genType: props.record.genType,
        id: props.record.id,
        moduleName: props.record.moduleName,
        schemaName: props.record.schemaName,
        tableName: props.record.tableName,
        tableComment: props.record.tableComment,
      };
    } else {
      formState.value = {
        businessName: '',
        moduleName: '',
        tableName: '',
      };
    }
  }
});

async function handleOk() {
  try {
    await formRef.value?.validateFields();
    confirmLoading.value = true;
    await editGenCodesApi(formState.value);
    message.success('操作成功');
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
    :title="record ? '编辑生成配置' : '新增生成配置'"
    width="600px"
    @ok="handleOk"
  >
    <a-form
      ref="formRef"
      :label-col="{ span: 5 }"
      :model="formState"
      :rules="rules"
    >
      <a-form-item label="表名" name="tableName">
        <a-input
          v-model:value="formState.tableName"
          :disabled="!!record"
          placeholder="请输入表名"
        />
      </a-form-item>
      <a-form-item label="表注释" name="tableComment">
        <a-input
          v-model:value="formState.tableComment"
          placeholder="请输入表注释"
        />
      </a-form-item>
      <a-form-item label="模块名称" name="moduleName">
        <a-input
          v-model:value="formState.moduleName"
          placeholder="请输入模块名称"
        />
      </a-form-item>
      <a-form-item label="业务名称" name="businessName">
        <a-input
          v-model:value="formState.businessName"
          placeholder="请输入业务名称"
        />
      </a-form-item>
      <a-form-item label="Schema" name="schemaName">
        <a-input
          v-model:value="formState.schemaName"
          placeholder="请输入Schema名称"
        />
      </a-form-item>
      <a-form-item label="生成类型" name="genType">
        <a-select v-model:value="formState.genType" placeholder="请选择生成类型">
          <a-select-option :value="0">单表</a-select-option>
          <a-select-option :value="1">树表</a-select-option>
        </a-select>
      </a-form-item>
      <a-form-item label="生成模板" name="genTemplate">
        <a-input
          v-model:value="formState.genTemplate"
          placeholder="请输入生成模板"
        />
      </a-form-item>
      <a-form-item label="备注" name="remark">
        <a-textarea
          v-model:value="formState.remark"
          :rows="3"
          placeholder="请输入备注"
        />
      </a-form-item>
    </a-form>
  </a-modal>
</template>

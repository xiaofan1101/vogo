<script lang="ts" setup>
import { nextTick, ref, watch } from 'vue';

import { message } from 'ant-design-vue';

import { type DictDataApi, editDictDataApi } from '#/api/system/dict-data';

defineOptions({ name: 'DictDataEdit' });

const props = defineProps<{
  dictType: string;
  record?: DictDataApi.Item;
}>();

const emit = defineEmits<{
  success: [];
}>();

const open = defineModel<boolean>('open', { default: false });

const confirmLoading = ref(false);
const formRef = ref();
const formState = ref<DictDataApi.EditParams>({
  dictType: '',
  label: '',
  value: '',
  cssClass: '',
  listClass: '',
  isDefault: 0,
  sort: 0,
  status: 1,
  remark: '',
});

const rules = {
  label: [{ message: '请输入数据标签', required: true, trigger: 'blur' }],
  value: [{ message: '请输入数据键值', required: true, trigger: 'blur' }],
};

watch(open, async (val) => {
  if (val) {
    await nextTick();
    if (props.record) {
      formState.value = {
        id: props.record.id,
        dictType: props.record.dictType,
        label: props.record.label,
        value: props.record.value,
        cssClass: props.record.cssClass,
        listClass: props.record.listClass,
        isDefault: props.record.isDefault,
        sort: props.record.sort,
        status: props.record.status,
        remark: props.record.remark,
      };
    } else {
      formState.value = {
        dictType: props.dictType,
        label: '',
        value: '',
        cssClass: '',
        listClass: '',
        isDefault: 0,
        sort: 0,
        status: 1,
        remark: '',
      };
    }
  }
});

async function handleOk() {
  try {
    await formRef.value?.validateFields();
    confirmLoading.value = true;
    await editDictDataApi(formState.value);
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
    :title="record ? '编辑字典数据' : '新增字典数据'"
    :width="600"
    @ok="handleOk"
  >
    <a-form
      ref="formRef"
      :label-col="{ sm: { span: 5 }, xs: { span: 24 } }"
      :model="formState"
      :rules="rules"
      :wrapper-col="{ sm: { span: 19 }, xs: { span: 24 } }"
    >
      <a-form-item label="数据标签" name="label">
        <a-input v-model:value="formState.label" placeholder="请输入数据标签" />
      </a-form-item>
      <a-form-item label="数据键值" name="value">
        <a-input v-model:value="formState.value" placeholder="请输入数据键值" />
      </a-form-item>
      <a-form-item label="样式属性" name="cssClass">
        <a-input v-model:value="formState.cssClass" placeholder="请输入样式属性" />
      </a-form-item>
      <a-form-item label="回显样式" name="listClass">
        <a-select v-model:value="formState.listClass" allow-clear placeholder="请选择回显样式">
          <a-select-option value="default">默认</a-select-option>
          <a-select-option value="success">成功</a-select-option>
          <a-select-option value="warning">警告</a-select-option>
          <a-select-option value="error">错误</a-select-option>
          <a-select-option value="processing">处理中</a-select-option>
        </a-select>
      </a-form-item>
      <a-form-item label="是否默认" name="isDefault">
        <a-select v-model:value="formState.isDefault" placeholder="请选择">
          <a-select-option :value="1">是</a-select-option>
          <a-select-option :value="0">否</a-select-option>
        </a-select>
      </a-form-item>
      <a-form-item label="排序" name="sort">
        <a-input-number
          v-model:value="formState.sort"
          :min="0"
          placeholder="请输入排序"
          style="width: 100%"
        />
      </a-form-item>
      <a-form-item label="状态" name="status">
        <a-select v-model:value="formState.status" placeholder="请选择状态">
          <a-select-option :value="1">正常</a-select-option>
          <a-select-option :value="0">停用</a-select-option>
        </a-select>
      </a-form-item>
      <a-form-item label="备注" name="remark">
        <a-textarea v-model:value="formState.remark" :rows="3" placeholder="请输入备注" />
      </a-form-item>
    </a-form>
  </a-modal>
</template>

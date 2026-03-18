<script lang="ts" setup>
import { nextTick, ref, watch } from "vue";

import { type ConfigApi, editConfigApi } from "#/api/system/config";

import { message } from "ant-design-vue";

defineOptions({ name: "ConfigEdit" });

const props = defineProps<{
  record?: ConfigApi.Item;
}>();

const emit = defineEmits<{
  success: [];
}>();

const open = defineModel<boolean>("open", { default: false });

const confirmLoading = ref(false);
const formRef = ref();
const formState = ref<ConfigApi.EditParams>({
  groupName: "",
  name: "",
  key: "",
  value: "",
  type: "",
  sort: 0,
  status: 1,
  remark: "",
});

const rules = {
  groupName: [{ message: "请输入分组名称", required: true, trigger: "blur" }],
  key: [{ message: "请输入配置键", required: true, trigger: "blur" }],
  name: [{ message: "请输入配置名称", required: true, trigger: "blur" }],
  value: [{ message: "请输入配置值", required: true, trigger: "blur" }],
};

watch(open, async (val) => {
  if (val) {
    await nextTick();
    if (props.record) {
      formState.value = {
        id: props.record.id,
        groupName: props.record.groupName,
        name: props.record.name,
        key: props.record.key,
        value: props.record.value,
        type: props.record.type,
        sort: props.record.sort,
        status: props.record.status,
        remark: props.record.remark,
      };
    } else {
      formState.value = {
        groupName: "",
        name: "",
        key: "",
        value: "",
        type: "",
        sort: 0,
        status: 1,
        remark: "",
      };
    }
  }
});

async function handleOk() {
  try {
    await formRef.value?.validateFields();
    confirmLoading.value = true;
    await editConfigApi(formState.value);
    message.success("操作成功");
    open.value = false;
    emit("success");
  } finally {
    confirmLoading.value = false;
  }
}
</script>

<template>
  <a-modal
    v-model:open="open"
    :confirm-loading="confirmLoading"
    :title="record ? '编辑配置' : '新增配置'"
    @ok="handleOk"
  >
    <a-form ref="formRef" :label-col="{ span: 5 }" :model="formState" :rules="rules">
      <a-form-item label="分组名称" name="groupName">
        <a-input v-model:value="formState.groupName" placeholder="请输入分组名称" />
      </a-form-item>
      <a-form-item label="配置名称" name="name">
        <a-input v-model:value="formState.name" placeholder="请输入配置名称" />
      </a-form-item>
      <a-form-item label="配置键" name="key">
        <a-input v-model:value="formState.key" placeholder="请输入配置键" />
      </a-form-item>
      <a-form-item label="配置值" name="value">
        <a-textarea v-model:value="formState.value" :rows="3" placeholder="请输入配置值" />
      </a-form-item>
      <a-form-item label="配置类型" name="type">
        <a-input v-model:value="formState.type" placeholder="请输入配置类型" />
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

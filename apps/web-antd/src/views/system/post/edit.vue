<script lang="ts" setup>
import { nextTick, ref, watch } from "vue";

import { editPostApi, type PostApi } from "#/api/system/post";

import { message } from "ant-design-vue";

defineOptions({ name: "PostEdit" });

const props = defineProps<{
  record?: PostApi.Item;
}>();

const emit = defineEmits<{
  success: [];
}>();

const open = defineModel<boolean>("open", { default: false });

const confirmLoading = ref(false);
const formRef = ref();
const formState = ref<PostApi.EditParams>({
  code: "",
  name: "",
  sort: 0,
  status: 1,
  remark: "",
});

const rules = {
  code: [{ message: "请输入岗位编码", required: true, trigger: "blur" }],
  name: [{ message: "请输入岗位名称", required: true, trigger: "blur" }],
};

watch(open, async (val) => {
  if (val) {
    await nextTick();
    if (props.record) {
      formState.value = {
        code: props.record.code,
        id: props.record.id,
        name: props.record.name,
        remark: props.record.remark,
        sort: props.record.sort,
        status: props.record.status,
      };
    } else {
      formState.value = {
        code: "",
        name: "",
        remark: "",
        sort: 0,
        status: 1,
      };
    }
  }
});

async function handleOk() {
  try {
    await formRef.value?.validateFields();
    confirmLoading.value = true;
    await editPostApi(formState.value);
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
    :title="record ? '编辑岗位' : '新增岗位'"
    @ok="handleOk"
  >
    <a-form ref="formRef" :label-col="{ span: 5 }" :model="formState" :rules="rules">
      <a-form-item label="岗位名称" name="name">
        <a-input v-model:value="formState.name" placeholder="请输入岗位名称" />
      </a-form-item>
      <a-form-item label="岗位编码" name="code">
        <a-input v-model:value="formState.code" placeholder="请输入岗位编码" />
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

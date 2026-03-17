<script lang="ts" setup>
import { nextTick, ref, watch } from "vue";

import { editDictTypeApi, type DictTypeApi } from "#/api/system/dict-type";

import { message } from "ant-design-vue";

defineOptions({ name: "DictTypeEdit" });

const props = defineProps<{
  record?: DictTypeApi.Item;
}>();

const emit = defineEmits<{
  success: [];
}>();

const open = defineModel<boolean>("open", { default: false });

const confirmLoading = ref(false);
const formRef = ref();
const formState = ref<DictTypeApi.EditParams>({
  name: "",
  type: "",
  sort: 0,
  status: 1,
  remark: "",
});

const rules = {
  name: [{ message: "请输入字典名称", required: true, trigger: "blur" }],
  type: [{ message: "请输入字典类型", required: true, trigger: "blur" }],
};

watch(open, async (val) => {
  if (val) {
    await nextTick();
    if (props.record) {
      formState.value = {
        id: props.record.id,
        name: props.record.name,
        type: props.record.type,
        remark: props.record.remark,
        sort: props.record.sort,
        status: props.record.status,
      };
    } else {
      formState.value = {
        name: "",
        type: "",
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
    await editDictTypeApi(formState.value);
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
    :title="record ? '编辑字典类型' : '新增字典类型'"
    @ok="handleOk"
  >
    <a-form ref="formRef" :label-col="{ span: 5 }" :model="formState" :rules="rules">
      <a-form-item label="字典名称" name="name">
        <a-input v-model:value="formState.name" placeholder="请输入字典名称" />
      </a-form-item>
      <a-form-item label="字典类型" name="type">
        <a-input v-model:value="formState.type" placeholder="请输入字典类型" />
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

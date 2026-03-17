<script lang="ts" setup>
import { nextTick, ref, watch } from "vue";

import { editNoticeApi, type NoticeApi } from "#/api/system/notice";

import { message } from "ant-design-vue";

defineOptions({ name: "NoticeEdit" });

const props = defineProps<{
  record?: NoticeApi.Item;
}>();

const emit = defineEmits<{
  success: [];
}>();

const open = defineModel<boolean>("open", { default: false });

const confirmLoading = ref(false);
const formRef = ref();
const formState = ref<NoticeApi.EditParams>({
  title: "",
  content: "",
  type: 1,
  status: 1,
  sort: 0,
  remark: "",
});

const rules = {
  title: [{ message: "请输入标题", required: true, trigger: "blur" }],
  content: [{ message: "请输入内容", required: true, trigger: "blur" }],
};

watch(open, async (val) => {
  if (val) {
    await nextTick();
    if (props.record) {
      formState.value = {
        id: props.record.id,
        title: props.record.title,
        content: props.record.content,
        type: props.record.type,
        status: props.record.status,
        sort: props.record.sort,
        remark: props.record.remark,
      };
    } else {
      formState.value = {
        title: "",
        content: "",
        type: 1,
        status: 1,
        sort: 0,
        remark: "",
      };
    }
  }
});

async function handleOk() {
  try {
    await formRef.value?.validateFields();
    confirmLoading.value = true;
    await editNoticeApi(formState.value);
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
    :title="record ? '编辑公告' : '新增公告'"
    width="600px"
    @ok="handleOk"
  >
    <a-form ref="formRef" :label-col="{ span: 5 }" :model="formState" :rules="rules">
      <a-form-item label="标题" name="title">
        <a-input v-model:value="formState.title" placeholder="请输入标题" />
      </a-form-item>
      <a-form-item label="类型" name="type">
        <a-select v-model:value="formState.type" placeholder="请选择类型">
          <a-select-option :value="1">通知</a-select-option>
          <a-select-option :value="2">公告</a-select-option>
        </a-select>
      </a-form-item>
      <a-form-item label="内容" name="content">
        <a-textarea v-model:value="formState.content" :rows="6" placeholder="请输入内容" />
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

<script lang="ts" setup>
import { nextTick, ref, watch } from "vue";

import { type CronApi, editCronApi } from "#/api/system/cron";

import { message } from "ant-design-vue";

defineOptions({ name: "CronEdit" });

const props = defineProps<{
  record?: CronApi.Item;
}>();

const emit = defineEmits<{
  success: [];
}>();

const open = defineModel<boolean>("open", { default: false });

const confirmLoading = ref(false);
const formRef = ref();
const formState = ref<CronApi.EditParams>({
  name: "",
  groupName: "",
  invokeTarget: "",
  cronExpression: "",
  misfirePolicy: 1,
  concurrent: 0,
  status: 1,
  sort: 0,
  remark: "",
});

const rules = {
  name: [{ message: "请输入任务名称", required: true, trigger: "blur" }],
  invokeTarget: [{ message: "请输入调用目标", required: true, trigger: "blur" }],
  cronExpression: [{ message: "请输入Cron表达式", required: true, trigger: "blur" }],
};

watch(open, async (val) => {
  if (val) {
    await nextTick();
    if (props.record) {
      formState.value = {
        id: props.record.id,
        name: props.record.name,
        groupName: props.record.groupName,
        invokeTarget: props.record.invokeTarget,
        cronExpression: props.record.cronExpression,
        misfirePolicy: props.record.misfirePolicy,
        concurrent: props.record.concurrent,
        status: props.record.status,
        sort: props.record.sort,
        remark: props.record.remark,
      };
    } else {
      formState.value = {
        name: "",
        groupName: "",
        invokeTarget: "",
        cronExpression: "",
        misfirePolicy: 1,
        concurrent: 0,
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
    await editCronApi(formState.value);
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
    :title="record ? '编辑任务' : '新增任务'"
    width="600px"
    @ok="handleOk"
  >
    <a-form ref="formRef" :label-col="{ span: 5 }" :model="formState" :rules="rules">
      <a-form-item label="任务名称" name="name">
        <a-input v-model:value="formState.name" placeholder="请输入任务名称" />
      </a-form-item>
      <a-form-item label="任务分组" name="groupName">
        <a-input v-model:value="formState.groupName" placeholder="请输入任务分组" />
      </a-form-item>
      <a-form-item label="调用目标" name="invokeTarget">
        <a-input v-model:value="formState.invokeTarget" placeholder="请输入调用目标" />
      </a-form-item>
      <a-form-item label="Cron表达式" name="cronExpression">
        <a-input v-model:value="formState.cronExpression" placeholder="请输入Cron表达式" />
      </a-form-item>
      <a-form-item label="执行策略" name="misfirePolicy">
        <a-select v-model:value="formState.misfirePolicy" placeholder="请选择执行策略">
          <a-select-option :value="1">立即执行</a-select-option>
          <a-select-option :value="2">执行一次</a-select-option>
          <a-select-option :value="3">放弃执行</a-select-option>
        </a-select>
      </a-form-item>
      <a-form-item label="是否并发" name="concurrent">
        <a-select v-model:value="formState.concurrent" placeholder="请选择">
          <a-select-option :value="0">禁止</a-select-option>
          <a-select-option :value="1">允许</a-select-option>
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

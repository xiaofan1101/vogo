<script lang="ts" setup>
import { nextTick, ref, watch } from "vue";

import { message, type TreeSelectProps } from "ant-design-vue";

import { type DeptApi, editDeptApi, getDeptListApi } from "#/api/system/dept";

defineOptions({ name: "DeptEdit" });

const props = defineProps<{
  record?: DeptApi.Item;
}>();

const emit = defineEmits<{
  success: [];
}>();

const open = defineModel<boolean>("open", { default: false });

const confirmLoading = ref(false);
const deptTree = ref<TreeSelectProps["treeData"]>([]);
const formRef = ref();
const formState = ref<DeptApi.EditParams>({
  name: "",
  pid: "0",
  leader: "",
  phone: "",
  email: "",
  status: 1,
  sort: 0,
  remark: "",
});

const rules = {
  name: [{ message: "请输入部门名称", required: true, trigger: "blur" }],
};

/** 构建树形数据 */
function buildTreeData(list: DeptApi.Item[]): TreeSelectProps["treeData"] {
  return list.map((item) => ({
    children: item.children ? buildTreeData(item.children) : [],
    title: item.name,
    value: item.id,
  }));
}

/** 加载部门树 */
async function loadDeptTree() {
  const data = await getDeptListApi();
  deptTree.value = [{ children: buildTreeData(data), title: "顶级部门", value: "0" }];
}

watch(open, async (val) => {
  if (val) {
    await loadDeptTree();
    await nextTick();
    formState.value = props.record
      ? {
          email: props.record.email,
          id: props.record.id,
          leader: props.record.leader,
          name: props.record.name,
          phone: props.record.phone,
          pid: props.record.pid,
          remark: props.record.remark,
          sort: props.record.sort,
          status: props.record.status,
        }
      : {
          email: "",
          leader: "",
          name: "",
          phone: "",
          pid: "0",
          remark: "",
          sort: 0,
          status: 1,
        };
  }
});

async function handleOk() {
  try {
    await formRef.value?.validateFields();
    confirmLoading.value = true;
    await editDeptApi(formState.value);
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
    :title="record ? '编辑部门' : '新增部门'"
    @ok="handleOk"
  >
    <a-form ref="formRef" :label-col="{ span: 5 }" :model="formState" :rules="rules">
      <a-form-item label="上级部门" name="pid">
        <a-tree-select
          v-model:value="formState.pid"
          :tree-data="deptTree"
          allow-clear
          placeholder="请选择上级部门"
          tree-default-expand-all
        />
      </a-form-item>
      <a-form-item label="部门名称" name="name">
        <a-input v-model:value="formState.name" placeholder="请输入部门名称" />
      </a-form-item>
      <a-form-item label="负责人" name="leader">
        <a-input v-model:value="formState.leader" placeholder="请输入负责人" />
      </a-form-item>
      <a-form-item label="联系电话" name="phone">
        <a-input v-model:value="formState.phone" placeholder="请输入联系电话" />
      </a-form-item>
      <a-form-item label="邮箱" name="email">
        <a-input v-model:value="formState.email" placeholder="请输入邮箱" />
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

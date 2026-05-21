<script lang="ts" setup>
import { nextTick, ref, watch } from "vue";

import { message, type TreeSelectProps } from "ant-design-vue";

import { editMenuApi, getMenuListApi, type MenuApi } from "#/api/system/menu";

defineOptions({ name: "MenuEdit" });

const props = defineProps<{
  record?: MenuApi.Item;
}>();

const emit = defineEmits<{
  success: [];
}>();

const open = defineModel<boolean>("open", { default: false });

const confirmLoading = ref(false);
const menuTree = ref<TreeSelectProps["treeData"]>([]);
const formRef = ref();
const formState = ref<MenuApi.EditParams>({
  affixTab: false,
  authCode: "",
  component: "",
  hideInMenu: false,
  icon: "",
  name: "",
  path: "",
  pid: "0",
  redirect: "",
  remark: "",
  sort: 0,
  status: 1,
  title: "",
  type: 0,
});

const rules = {
  name: [{ message: "请输入菜单名称", required: true, trigger: "blur" }],
  title: [{ message: "请输入菜单标题", required: true, trigger: "blur" }],
};

/** 菜单类型选项 */
const menuTypeOptions = [
  { label: "目录", value: 0 },
  { label: "菜单", value: 1 },
  { label: "按钮", value: 2 },
];

/** 构建树形数据 */
function buildTreeData(list: MenuApi.Item[]): TreeSelectProps["treeData"] {
  return list.map((item) => ({
    children: item.children ? buildTreeData(item.children) : [],
    title: item.title,
    value: item.id,
  }));
}

/** 加载菜单树 */
async function loadMenuTree() {
  const data = await getMenuListApi();
  menuTree.value = [{ children: buildTreeData(data), title: "顶级菜单", value: "0" }];
}

watch(open, async (val) => {
  if (val) {
    await loadMenuTree();
    await nextTick();
    formState.value = props.record
      ? {
          affixTab: props.record.affixTab,
          authCode: props.record.authCode,
          component: props.record.component,
          hideInMenu: props.record.hideInMenu,
          icon: props.record.icon,
          id: props.record.id,
          name: props.record.name,
          path: props.record.path,
          pid: props.record.pid,
          redirect: props.record.redirect,
          remark: props.record.remark,
          sort: props.record.sort,
          status: props.record.status,
          title: props.record.title,
          type: props.record.type,
        }
      : {
          affixTab: false,
          authCode: "",
          component: "",
          hideInMenu: false,
          icon: "",
          name: "",
          path: "",
          pid: "0",
          redirect: "",
          remark: "",
          sort: 0,
          status: 1,
          title: "",
          type: 0,
        };
  }
});

async function handleOk() {
  try {
    await formRef.value?.validateFields();
    confirmLoading.value = true;
    await editMenuApi(formState.value);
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
    :title="record ? '编辑菜单' : '新增菜单'"
    :width="640"
    @ok="handleOk"
  >
    <a-form ref="formRef" :label-col="{ span: 5 }" :model="formState" :rules="rules">
      <a-form-item label="上级菜单" name="pid">
        <a-tree-select
          v-model:value="formState.pid"
          :tree-data="menuTree"
          allow-clear
          placeholder="请选择上级菜单"
          tree-default-expand-all
        />
      </a-form-item>
      <a-form-item label="菜单类型" name="type">
        <a-radio-group v-model:value="formState.type" :options="menuTypeOptions" />
      </a-form-item>
      <a-form-item label="菜单名称" name="name">
        <a-input v-model:value="formState.name" placeholder="请输入菜单名称（路由name）" />
      </a-form-item>
      <a-form-item label="菜单标题" name="title">
        <a-input v-model:value="formState.title" placeholder="请输入菜单标题（显示名称）" />
      </a-form-item>
      <a-form-item v-if="formState.type !== 2" label="路由路径" name="path">
        <a-input v-model:value="formState.path" placeholder="请输入路由路径" />
      </a-form-item>
      <a-form-item v-if="formState.type === 1" label="组件路径" name="component">
        <a-input v-model:value="formState.component" placeholder="请输入组件路径" />
      </a-form-item>
      <a-form-item v-if="formState.type !== 2" label="图标" name="icon">
        <a-input v-model:value="formState.icon" placeholder="请输入图标名称" />
      </a-form-item>
      <a-form-item v-if="formState.type === 2" label="权限标识" name="authCode">
        <a-input v-model:value="formState.authCode" placeholder="请输入权限标识" />
      </a-form-item>
      <a-form-item v-if="formState.type === 0" label="重定向" name="redirect">
        <a-input v-model:value="formState.redirect" placeholder="请输入重定向路径" />
      </a-form-item>
      <a-form-item v-if="formState.type !== 2" label="隐藏菜单" name="hideInMenu">
        <a-switch v-model:checked="formState.hideInMenu" />
      </a-form-item>
      <a-form-item v-if="formState.type === 1" label="固定标签" name="affixTab">
        <a-switch v-model:checked="formState.affixTab" />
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

<script lang="ts" setup>
import { nextTick, ref, watch } from "vue";

import { getMenuListApi, type MenuApi } from "#/api/system/menu";
import { editRoleApi, getRoleMenuIdsApi, type RoleApi } from "#/api/system/role";

import { message } from "ant-design-vue";

defineOptions({ name: "RoleEdit" });

const props = defineProps<{
  record?: RoleApi.Item;
}>();

const emit = defineEmits<{
  success: [];
}>();

const open = defineModel<boolean>("open", { default: false });

const confirmLoading = ref(false);
const formRef = ref();
const menuTreeData = ref<any[]>([]);
const checkedKeys = ref<number[]>([]);
const formState = ref<RoleApi.EditParams>({
  code: "",
  name: "",
  sort: 0,
  status: 1,
  remark: "",
});

const rules = {
  code: [{ message: "请输入角色编码", required: true, trigger: "blur" }],
  name: [{ message: "请输入角色名称", required: true, trigger: "blur" }],
};

/** 构建树形数据 */
function buildTreeData(list: MenuApi.Item[]): any[] {
  return list.map((item) => ({
    children: item.children?.length ? buildTreeData(item.children) : undefined,
    key: item.id,
    title: item.title,
  }));
}

/** 获取所有叶子节点ID */
function getLeafKeys(list: MenuApi.Item[], checkedIds: number[]): number[] {
  const leafKeys: number[] = [];
  function walk(items: MenuApi.Item[]) {
    for (const item of items) {
      if (item.children?.length) {
        walk(item.children);
      } else if (checkedIds.includes(item.id)) {
        leafKeys.push(item.id);
      }
    }
  }
  walk(list);
  return leafKeys;
}

let allMenuList: MenuApi.Item[] = [];

/** 加载菜单树 */
async function loadMenuTree() {
  allMenuList = await getMenuListApi();
  menuTreeData.value = buildTreeData(allMenuList);
}

watch(open, async (val) => {
  if (val) {
    await loadMenuTree();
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
      // 加载角色已有菜单权限
      const menuIds = await getRoleMenuIdsApi(props.record.id);
      // 只勾选叶子节点，避免父节点自动全选子节点
      checkedKeys.value = getLeafKeys(allMenuList, menuIds);
    } else {
      formState.value = {
        code: "",
        name: "",
        remark: "",
        sort: 0,
        status: 1,
      };
      checkedKeys.value = [];
    }
  }
});

/** 获取所有树节点ID（用于提交时收集全部勾选+半选的ID） */
function getAllCheckedKeys(checked: number[], halfChecked: number[]): number[] {
  return [...checked, ...halfChecked];
}

const halfCheckedKeys = ref<number[]>([]);

function handleCheck(checked: number[] | { checked: number[]; halfChecked: number[] }, _e: any) {
  if (Array.isArray(checked)) {
    checkedKeys.value = checked;
    halfCheckedKeys.value = _e.halfCheckedKeys || [];
  } else {
    checkedKeys.value = checked.checked;
    halfCheckedKeys.value = checked.halfChecked;
  }
}

async function handleOk() {
  try {
    await formRef.value?.validateFields();
    confirmLoading.value = true;
    await editRoleApi({
      ...formState.value,
      menuIds: getAllCheckedKeys(checkedKeys.value, halfCheckedKeys.value),
    });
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
    :title="record ? '编辑角色' : '新增角色'"
    :width="640"
    @ok="handleOk"
  >
    <a-form ref="formRef" :label-col="{ span: 5 }" :model="formState" :rules="rules">
      <a-form-item label="角色名称" name="name">
        <a-input v-model:value="formState.name" placeholder="请输入角色名称" />
      </a-form-item>
      <a-form-item label="角色编码" name="code">
        <a-input v-model:value="formState.code" placeholder="请输入角色编码" />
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
      <a-form-item label="菜单权限">
        <div class="max-h-[300px] w-full overflow-auto rounded border border-gray-200 p-2">
          <a-tree
            :checked-keys="checkedKeys"
            :tree-data="menuTreeData"
            checkable
            check-strictly
            default-expand-all
            @check="handleCheck"
          />
        </div>
      </a-form-item>
    </a-form>
  </a-modal>
</template>

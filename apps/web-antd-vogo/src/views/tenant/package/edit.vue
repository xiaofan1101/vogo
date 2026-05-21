<script lang="ts" setup>
import { nextTick, ref, watch } from "vue";

import { message } from "ant-design-vue";

import { getMenuListApi, type MenuApi } from "#/api/system/menu";
import {
  editTenantPackageApi,
  getTenantPackageDetailApi,
  type TenantPackageApi,
} from "#/api/tenant/package";

defineOptions({ name: "TenantPackageEdit" });

const props = defineProps<{
  record?: TenantPackageApi.Item;
}>();

const emit = defineEmits<{
  success: [];
}>();

const open = defineModel<boolean>("open", { default: false });

const confirmLoading = ref(false);
const formRef = ref();
const menuTreeData = ref<any[]>([]);
const checkedKeys = ref<number[]>([]);
const halfCheckedKeys = ref<number[]>([]);
const formState = ref<TenantPackageApi.EditParams>({
  code: "",
  name: "",
  maxUsers: 0,
  maxStorage: 0,
  maxApps: 0,
  monthlyPriceCents: 0,
  sort: 0,
  status: 1,
  remark: "",
});

const rules = {
  code: [{ message: "请输入套餐编码", required: true, trigger: "blur" }],
  name: [{ message: "请输入套餐名称", required: true, trigger: "blur" }],
};

/** 构建树形数据 */
function buildTreeData(list: MenuApi.Item[]): any[] {
  return list.map((item) => ({
    children: item.children?.length ? buildTreeData(item.children) : undefined,
    key: Number(item.id),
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
      } else if (checkedIds.includes(Number(item.id))) {
        leafKeys.push(Number(item.id));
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
        maxUsers: props.record.maxUsers,
        maxStorage: props.record.maxStorage,
        maxApps: props.record.maxApps,
        monthlyPriceCents: props.record.monthlyPriceCents,
        sort: props.record.sort,
        status: props.record.status,
        remark: props.record.remark,
      };
      // 加载套餐已有菜单权限
      const detail = await getTenantPackageDetailApi(props.record.id);
      // 只勾选叶子节点，避免父节点自动全选子节点
      checkedKeys.value = getLeafKeys(allMenuList, detail.menuIds);
      halfCheckedKeys.value = [];
    } else {
      formState.value = {
        code: "",
        name: "",
        maxUsers: 0,
        maxStorage: 0,
        maxApps: 0,
        monthlyPriceCents: 0,
        sort: 0,
        status: 1,
        remark: "",
      };
      checkedKeys.value = [];
      halfCheckedKeys.value = [];
    }
  }
});

/** 获取所有树节点ID（用于提交时收集全部勾选+半选的ID） */
function getAllCheckedKeys(checked: number[], halfChecked: number[]): number[] {
  return [...checked, ...halfChecked];
}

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
    await editTenantPackageApi({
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
    :title="record ? '编辑套餐' : '新增套餐'"
    :width="640"
    @ok="handleOk"
  >
    <a-form ref="formRef" :label-col="{ span: 5 }" :model="formState" :rules="rules">
      <a-form-item label="套餐名称" name="name">
        <a-input v-model:value="formState.name" placeholder="请输入套餐名称" />
      </a-form-item>
      <a-form-item label="套餐编码" name="code">
        <a-input v-model:value="formState.code" placeholder="请输入套餐编码" />
      </a-form-item>
      <a-form-item label="最大用户数" name="maxUsers">
        <a-input-number
          v-model:value="formState.maxUsers"
          :min="0"
          placeholder="0表示不限"
          style="width: 100%"
        />
      </a-form-item>
      <a-form-item label="最大存储(MB)" name="maxStorage">
        <a-input-number
          v-model:value="formState.maxStorage"
          :min="0"
          placeholder="0表示不限"
          style="width: 100%"
        />
      </a-form-item>
      <a-form-item label="最大应用数" name="maxApps">
        <a-input-number
          v-model:value="formState.maxApps"
          :min="0"
          placeholder="0表示不限"
          style="width: 100%"
        />
      </a-form-item>
      <a-form-item label="单月价格(分)" name="monthlyPriceCents">
        <a-input-number
          v-model:value="formState.monthlyPriceCents"
          :min="0"
          placeholder="0表示免费或线下定价"
          style="width: 100%"
        />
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
          <a-select-option :value="2">停用</a-select-option>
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

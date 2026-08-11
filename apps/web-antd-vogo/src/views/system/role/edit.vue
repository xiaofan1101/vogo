<script lang="ts" setup>
import { computed, nextTick, ref, watch } from 'vue';

import { message, type TreeSelectProps } from 'ant-design-vue';

import { type DeptApi, getDeptListApi } from '#/api/system/dept';
import { getMenuListApi, type MenuApi } from '#/api/system/menu';
import { editRoleApi, getRoleMenuIdsApi, type RoleApi } from '#/api/system/role';

defineOptions({ name: 'RoleEdit' });

const props = defineProps<{
  record?: RoleApi.Item;
}>();

const emit = defineEmits<{
  success: [];
}>();
type ValidityMode = 'limited' | 'permanent';
type ValidityRange = [null | string, null | string];

const open = defineModel<boolean>('open', { default: false });

const confirmLoading = ref(false);
const formRef = ref();
const menuTreeData = ref<any[]>([]);
const deptTreeData = ref<TreeSelectProps['treeData']>([]);
const checkedKeys = ref<string[]>([]);
const validityMode = ref<ValidityMode>('permanent');
const formState = ref<RoleApi.EditParams>({
  code: '',
  dataScope: 3,
  deptIds: [],
  fieldPermissions: [],
  name: '',
  sort: 0,
  status: 1,
  remark: '',
  validFrom: undefined,
  validUntil: undefined,
});

const validityRange = computed<ValidityRange>({
  get: (): ValidityRange => [formState.value.validFrom ?? null, formState.value.validUntil ?? null],
  set: ([validFrom, validUntil]: ValidityRange) => {
    formState.value.validFrom = validFrom ?? undefined;
    formState.value.validUntil = validUntil ?? undefined;
  },
});

const isPlatformSuperRole = computed(() => props.record?.code === 'superadmin');

const rules = {
  code: [{ message: '请输入角色编码', required: true, trigger: 'blur' }],
  name: [{ message: '请输入角色名称', required: true, trigger: 'blur' }],
};

/** 构建树形数据 */
function buildTreeData(list: MenuApi.Item[]): any[] {
  return list.map((item) => ({
    children: item.children?.length ? buildTreeData(item.children) : undefined,
    key: item.id,
    title: item.title,
  }));
}

function buildDeptTreeData(list: DeptApi.Item[]): TreeSelectProps['treeData'] {
  return list.map((item) => ({
    children: item.children?.length ? buildDeptTreeData(item.children) : undefined,
    title: item.name,
    value: item.id,
  }));
}

/** 获取所有叶子节点ID */
function getLeafKeys(list: MenuApi.Item[], checkedIds: string[]): string[] {
  const leafKeys: string[] = [];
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

async function loadDeptTree() {
  deptTreeData.value = buildDeptTreeData(await getDeptListApi());
}

watch(open, async (val) => {
  if (val) {
    await Promise.all([loadMenuTree(), loadDeptTree()]);
    await nextTick();
    validityMode.value =
      props.record?.validFrom || props.record?.validUntil ? 'limited' : 'permanent';
    if (props.record) {
      formState.value = {
        code: props.record.code,
        dataScope: props.record.dataScope,
        deptIds: props.record.deptIds || [],
        fieldPermissions: props.record.fieldPermissions || [],
        id: props.record.id,
        name: props.record.name,
        remark: props.record.remark,
        sort: props.record.sort,
        status: props.record.status,
        validFrom: props.record.validFrom,
        validUntil: props.record.validUntil,
      };
      // 加载角色已有菜单权限
      const menuIds = await getRoleMenuIdsApi(props.record.id);
      // 只勾选叶子节点，避免父节点自动全选子节点
      checkedKeys.value = getLeafKeys(allMenuList, menuIds);
    } else {
      formState.value = {
        code: '',
        dataScope: 3,
        deptIds: [],
        fieldPermissions: [],
        name: '',
        remark: '',
        sort: 0,
        status: 1,
        validFrom: undefined,
        validUntil: undefined,
      };
      checkedKeys.value = [];
    }
  }
});

/** 获取所有树节点ID（用于提交时收集全部勾选+半选的ID） */
function getAllCheckedKeys(checked: string[], halfChecked: string[]): string[] {
  return [...checked, ...halfChecked];
}

const halfCheckedKeys = ref<string[]>([]);

function handleCheck(checked: string[] | { checked: string[]; halfChecked: string[] }, _e: any) {
  if (Array.isArray(checked)) {
    checkedKeys.value = checked;
    halfCheckedKeys.value = _e.halfCheckedKeys || [];
  } else {
    checkedKeys.value = checked.checked;
    halfCheckedKeys.value = checked.halfChecked;
  }
}

function handleValidityModeChange(mode: ValidityMode) {
  if (mode === 'permanent') {
    formState.value.validFrom = undefined;
    formState.value.validUntil = undefined;
  }
}

async function handleOk() {
  try {
    await formRef.value?.validateFields();
    if (
      validityMode.value === 'limited' &&
      !formState.value.validFrom &&
      !formState.value.validUntil
    ) {
      message.warning('请至少设置生效时间或失效时间');
      return;
    }
    confirmLoading.value = true;
    await editRoleApi({
      ...formState.value,
      menuIds: getAllCheckedKeys(checkedKeys.value, halfCheckedKeys.value),
    });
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
    :title="record ? '编辑角色' : '新增角色'"
    :width="640"
    @ok="handleOk"
  >
    <a-form ref="formRef" :label-col="{ span: 5 }" :model="formState" :rules="rules">
      <a-form-item label="角色名称" name="name">
        <a-input v-model:value="formState.name" placeholder="请输入角色名称" />
      </a-form-item>
      <a-form-item label="角色编码" name="code">
        <a-input
          v-model:value="formState.code"
          :disabled="record?.isBuiltin"
          placeholder="请输入角色编码"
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
        <a-select
          v-model:value="formState.status"
          :disabled="isPlatformSuperRole"
          placeholder="请选择状态"
        >
          <a-select-option :value="1">正常</a-select-option>
          <a-select-option :value="2">停用</a-select-option>
        </a-select>
      </a-form-item>
      <a-form-item label="数据范围" name="dataScope">
        <a-select
          v-model:value="formState.dataScope"
          :disabled="isPlatformSuperRole"
          placeholder="请选择数据范围"
        >
          <a-select-option :value="1">全部数据</a-select-option>
          <a-select-option :value="2">本部门</a-select-option>
          <a-select-option :value="3">本部门及子部门</a-select-option>
          <a-select-option :value="4">仅本人</a-select-option>
        </a-select>
      </a-form-item>
      <a-form-item label="可见部门" name="deptIds">
        <a-tree-select
          v-model:value="formState.deptIds"
          :tree-data="deptTreeData"
          allow-clear
          multiple
          placeholder="可额外查看所选部门及其子部门的数据"
          tree-checkable
          tree-default-expand-all
        />
      </a-form-item>
      <a-form-item label="角色有效期">
        <a-space direction="vertical" class="w-full">
          <a-segmented
            v-model:value="validityMode"
            :disabled="isPlatformSuperRole"
            :options="[
              { label: '永久有效', value: 'permanent' },
              { label: '指定有效期', value: 'limited' },
            ]"
            @change="handleValidityModeChange"
          />
          <a-range-picker
            v-if="validityMode === 'limited'"
            v-model:value="validityRange"
            :allow-empty="[true, true]"
            :disabled="isPlatformSuperRole"
            :placeholder="['生效时间（可留空）', '失效时间（可留空）']"
            class="w-full"
            show-time
            value-format="YYYY-MM-DD HH:mm:ss"
          />
        </a-space>
      </a-form-item>
      <a-form-item label="字段权限" name="fieldPermissions">
        <a-checkbox-group v-model:value="formState.fieldPermissions">
          <a-checkbox value="system:user:email">用户邮箱</a-checkbox>
          <a-checkbox value="system:user:phone">用户手机号</a-checkbox>
        </a-checkbox-group>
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

<script lang="ts" setup>
import type { MenuApi } from '#/api/system/menu';
import type { TenantPackageApi } from '#/api/tenant/package';

import { computed, nextTick, ref, watch } from 'vue';

import { message } from 'ant-design-vue';

import { getMenuListApi } from '#/api/system/menu';
import {
  createTenantPackageApi,
  getTenantPackageDetailApi,
  updateTenantPackageApi,
} from '#/api/tenant/package';
import DictSelect from '#/components/dict-select.vue';
import FormDrawer from '#/components/form-drawer.vue';
import FormSection from '#/components/form-section.vue';
import ManualOrderInput from '#/components/manual-order-input.vue';
import { $t } from '#/locales';
import { validateEditorForm } from '#/utils/validate-editor-form';

import { buildPackageMenuTree, tenantBaselineMenuKeys } from './menu-tree';

defineOptions({ name: 'TenantPackageEdit' });

const props = defineProps<{
  record?: TenantPackageApi.Item;
}>();

const emit = defineEmits<{
  success: [];
}>();

const open = defineModel<boolean>('open', { default: false });

const confirmLoading = ref(false);
const formRef = ref();
const checkedKeys = ref<number[]>([]);
const halfCheckedKeys = ref<number[]>([]);
const formState = ref<TenantPackageApi.EditParams>({
  code: '',
  name: '',
  maxUsers: 0,
  maxStorage: 0,
  monthlyPriceCents: 0,
  allowCustomBrand: false,
  sort: undefined,
  status: 1,
  remark: '',
});

const rules = computed(() => ({
  code: [{ message: $t('tenant.package.validateCode'), required: true, trigger: 'blur' }],
  name: [{ message: $t('tenant.package.validateName'), required: true, trigger: 'blur' }],
}));

/** Get the selected leaf node IDs. */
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

const allMenuList = ref<MenuApi.Item[]>([]);
const menuTreeData = computed(() => buildPackageMenuTree(allMenuList.value));

/** Load the menu tree. */
async function loadMenuTree() {
  allMenuList.value = await getMenuListApi();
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
        monthlyPriceCents: props.record.monthlyPriceCents,
        allowCustomBrand: props.record.allowCustomBrand,
        sort: props.record.sort,
        status: props.record.status,
        remark: props.record.remark,
      };
      // Load the package's existing menu permissions.
      const detail = await getTenantPackageDetailApi(props.record.id);
      // Check only leaf nodes so parent nodes do not select all children.
      checkedKeys.value = withBaselineKeys(getLeafKeys(allMenuList.value, detail.menuIds));
      halfCheckedKeys.value = [];
    } else {
      formState.value = {
        code: '',
        name: '',
        maxUsers: 0,
        maxStorage: 0,
        monthlyPriceCents: 0,
        allowCustomBrand: false,
        sort: undefined,
        status: 1,
        remark: '',
      };
      checkedKeys.value = withBaselineKeys([]);
      halfCheckedKeys.value = [];
    }
  }
});

/** 租户基础菜单不由套餐决定，固定显示为已勾选。 */
function withBaselineKeys(keys: number[]): number[] {
  return [...new Set([...keys, ...tenantBaselineMenuKeys(allMenuList.value)])];
}

/** Collect fully and partially checked node IDs for submission. */
function getAllCheckedKeys(checked: number[], halfChecked: number[]): number[] {
  return [...checked, ...halfChecked];
}

function handleCheck(
  checked: number[] | { checked: number[]; halfChecked: number[] },
  info: { halfCheckedKeys?: number[] },
) {
  if (Array.isArray(checked)) {
    checkedKeys.value = checked;
    halfCheckedKeys.value = info.halfCheckedKeys || [];
  } else {
    checkedKeys.value = checked.checked;
    halfCheckedKeys.value = checked.halfChecked;
  }
}

async function handleOk() {
  if (!(await validateEditorForm(formRef.value))) return;
  try {
    confirmLoading.value = true;
    const { id: recordId, ...writeFields } = {
      ...formState.value,
      menuIds: getAllCheckedKeys(checkedKeys.value, halfCheckedKeys.value),
    };
    await (recordId
      ? updateTenantPackageApi({ ...writeFields, id: recordId })
      : createTenantPackageApi(writeFields));
    message.success($t('tenant.common.operationSuccess'));
    open.value = false;
    emit('success');
  } finally {
    confirmLoading.value = false;
  }
}
</script>

<template>
  <FormDrawer
    v-model:open="open"
    :confirm-loading="confirmLoading"
    :title="record ? $t('tenant.package.edit') : $t('tenant.package.new')"
    @ok="handleOk"
    icon="lucide:package"
  >
    <a-form layout="vertical" ref="formRef" scroll-to-first-error :model="formState" :rules="rules">
      <FormSection :title="$t('formLayout.basic')" icon="lucide:package">
        <a-form-item :label="$t('tenant.package.name')" name="name">
          <a-input
            v-model:value="formState.name"
            :placeholder="$t('tenant.package.validateName')"
          />
        </a-form-item>
        <a-form-item :label="$t('tenant.package.code')" name="code">
          <a-input
            v-model:value="formState.code"
            :placeholder="$t('tenant.package.validateCode')"
          />
        </a-form-item>
        <a-form-item :label="$t('tenant.package.maxUsers')" name="maxUsers">
          <a-input-number
            v-model:value="formState.maxUsers"
            :min="0"
            :placeholder="$t('tenant.package.unlimitedPlaceholder')"
            style="width: 100%"
          />
        </a-form-item>
        <a-form-item :label="$t('tenant.package.maxStorageMb')" name="maxStorage">
          <a-input-number
            v-model:value="formState.maxStorage"
            :min="0"
            :placeholder="$t('tenant.package.unlimitedPlaceholder')"
            style="width: 100%"
          />
        </a-form-item>
        <a-form-item :label="$t('tenant.package.monthlyPriceCents')" name="monthlyPriceCents">
          <a-input-number
            v-model:value="formState.monthlyPriceCents"
            :min="0"
            :placeholder="$t('tenant.package.freePricing')"
            style="width: 100%"
          />
        </a-form-item>
        <a-form-item
          :extra="$t('tenant.package.allowCustomBrandHint')"
          :label="$t('tenant.package.allowCustomBrand')"
          name="allowCustomBrand"
        >
          <a-switch v-model:checked="formState.allowCustomBrand" />
        </a-form-item>

        <a-form-item :label="$t('tenant.common.status')" name="status">
          <DictSelect
            v-model:value="formState.status"
            :placeholder="$t('tenant.list.validateStatus')"
            type="sys_common_status"
            value-type="number"
          />
        </a-form-item>
        <a-form-item class="field-wide" :label="$t('tenant.common.remark')" name="remark">
          <a-textarea
            v-model:value="formState.remark"
            :rows="3"
            :placeholder="$t('tenant.list.remarkPlaceholder')"
          />
        </a-form-item>
        <ManualOrderInput v-model:value="formState.sort" />
      </FormSection>
      <FormSection :title="$t('formLayout.permissions')" icon="lucide:shield-check">
        <a-form-item class="field-wide" :label="$t('tenant.package.menuPermissions')">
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
      </FormSection>
    </a-form>
  </FormDrawer>
</template>

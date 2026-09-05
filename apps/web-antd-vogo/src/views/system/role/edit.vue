<script lang="ts" setup>
import { computed, nextTick, ref, watch } from 'vue';

import { message, type TreeSelectProps } from 'ant-design-vue';

import { type DeptApi, getDeptListApi } from '#/api/system/dept';
import { getMenuListApi, type MenuApi } from '#/api/system/menu';
import {
  editRoleApi,
  getFieldPermissionCatalogApi,
  getRoleMenuIdsApi,
  type RoleApi,
} from '#/api/system/role';
import { $t } from '#/locales';
import { createFutureDateRangePresets } from '#/utils/date-picker-presets';
import { localizeBuiltInMenuTitle } from '#/utils/navigation';

import {
  type FieldPermissionMode,
  getFieldPermissionMode,
  materializeFieldPermissions,
  setFieldPermissionMode,
} from './field-permission-matrix';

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

const futureDateRangePresets = computed(() => createFutureDateRangePresets());
const confirmLoading = ref(false);
const formRef = ref();
const deptTreeData = ref<TreeSelectProps['treeData']>([]);
const fieldPermissionCatalog = ref<RoleApi.FieldPermissionResource[]>([]);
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

const fieldPermissionColumns = computed(() => [
  {
    dataIndex: 'resourceName',
    key: 'resource',
    title: $t('operations.fieldPermissions.resource'),
    width: 220,
  },
  {
    dataIndex: 'fieldName',
    key: 'field',
    title: $t('operations.fieldPermissions.field'),
    width: 220,
  },
  {
    dataIndex: 'sensitive',
    key: 'sensitive',
    title: $t('operations.fieldPermissions.sensitive'),
    width: 100,
  },
  { key: 'mode', title: $t('operations.fieldPermissions.mode'), width: 300 },
]);

const fieldPermissionRows = computed(() =>
  fieldPermissionCatalog.value.flatMap((resource) =>
    resource.fields.map((field) => ({
      field,
      fieldName: localizeFieldName(resource.code, field.code, field.name),
      key: `${resource.code}.${field.code}`,
      resourceCode: resource.code,
      resourceName: localizeResourceName(resource.code, resource.name),
      sensitive: field.sensitive,
    })),
  ),
);

const rules = computed(() => ({
  code: [{ message: $t('system.texts.enterARoleCode'), required: true, trigger: 'blur' }],
  name: [{ message: $t('system.texts.enterARoleName'), required: true, trigger: 'blur' }],
}));

/** Build tree data. */
function buildTreeData(list: MenuApi.Item[]): any[] {
  return list.map((item) => ({
    children: item.children?.length ? buildTreeData(item.children) : undefined,
    key: item.id,
    title: localizeBuiltInMenuTitle(item),
  }));
}

function buildDeptTreeData(list: DeptApi.Item[]): TreeSelectProps['treeData'] {
  return list.map((item) => ({
    children: item.children?.length ? buildDeptTreeData(item.children) : undefined,
    title: item.name,
    value: item.id,
  }));
}

/** Get every checked leaf node ID. */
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

const allMenuList = ref<MenuApi.Item[]>([]);
const menuTreeData = computed(() => buildTreeData(allMenuList.value));

/** Load the menu tree. */
async function loadMenuTree() {
  allMenuList.value = await getMenuListApi();
}

async function loadDeptTree() {
  deptTreeData.value = buildDeptTreeData(await getDeptListApi());
}

async function loadFieldPermissionCatalog() {
  fieldPermissionCatalog.value = await getFieldPermissionCatalogApi();
}

const resourceTranslationKeys: Record<string, string> = {
  'member:tenant-member': 'operations.fieldPermissions.resources.member',
  'system:user': 'operations.fieldPermissions.resources.user',
};

const fieldTranslationKeys: Record<string, string> = {
  'member:tenant-member.balance': 'operations.fieldPermissions.fields.balance',
  'member:tenant-member.birthday': 'operations.fieldPermissions.fields.birthday',
  'member:tenant-member.email': 'operations.fieldPermissions.fields.email',
  'member:tenant-member.phone': 'operations.fieldPermissions.fields.phone',
  'member:tenant-member.points': 'operations.fieldPermissions.fields.points',
  'member:tenant-member.realName': 'operations.fieldPermissions.fields.realName',
  'member:tenant-member.remark': 'operations.fieldPermissions.fields.remark',
  'system:user.email': 'operations.fieldPermissions.fields.email',
  'system:user.phone': 'operations.fieldPermissions.fields.phone',
  'system:user.realName': 'operations.fieldPermissions.fields.realName',
  'system:user.validFrom': 'operations.fieldPermissions.fields.validFrom',
  'system:user.validUntil': 'operations.fieldPermissions.fields.validUntil',
};

function localizeResourceName(code: string, fallback: string) {
  const key = resourceTranslationKeys[code];
  return key ? $t(key) : fallback || code;
}

function localizeFieldName(resource: string, field: string, fallback: string) {
  const key = fieldTranslationKeys[`${resource}.${field}`];
  return key ? $t(key) : fallback || field;
}

function fieldMode(row: (typeof fieldPermissionRows.value)[number]) {
  return getFieldPermissionMode(
    formState.value.fieldPermissions || [],
    row.resourceCode,
    row.field,
  );
}

function handleFieldModeChange(
  row: (typeof fieldPermissionRows.value)[number],
  mode: FieldPermissionMode,
) {
  formState.value.fieldPermissions = setFieldPermissionMode(
    formState.value.fieldPermissions || [],
    row.resourceCode,
    row.field.code,
    mode,
  );
}

watch(open, async (val) => {
  if (val) {
    await Promise.all([loadMenuTree(), loadDeptTree(), loadFieldPermissionCatalog()]);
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
      // Load the role's current menu permissions.
      const menuIds = await getRoleMenuIdsApi(props.record.id);
      // Check leaf nodes only so parent nodes do not automatically select every child.
      checkedKeys.value = getLeafKeys(allMenuList.value, menuIds);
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

/** Collect checked and partially checked node IDs for submission. */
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
      message.warning($t('system.texts.setAtLeastAnEffectiveTimeOrAnExpirationTime'));
      return;
    }
    confirmLoading.value = true;
    await editRoleApi({
      ...formState.value,
      fieldPermissions: materializeFieldPermissions(
        formState.value.fieldPermissions || [],
        fieldPermissionCatalog.value,
      ),
      menuIds: getAllCheckedKeys(checkedKeys.value, halfCheckedKeys.value),
    });
    message.success($t('system.texts.operationSuccessful'));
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
    :title="record ? $t('system.texts.editRole') : $t('system.texts.addRole')"
    :width="760"
    @ok="handleOk"
  >
    <a-form ref="formRef" :label-col="{ span: 5 }" :model="formState" :rules="rules">
      <a-form-item :label="$t('system.texts.roleName')" name="name">
        <a-input v-model:value="formState.name" :placeholder="$t('system.texts.enterARoleName')" />
      </a-form-item>
      <a-form-item :label="$t('system.texts.roleCode')" name="code">
        <a-input
          v-model:value="formState.code"
          :disabled="record?.isBuiltin"
          :placeholder="$t('system.texts.enterARoleCode')"
        />
      </a-form-item>
      <a-form-item :label="$t('system.texts.sortOrder')" name="sort">
        <a-input-number
          v-model:value="formState.sort"
          :min="0"
          :placeholder="$t('system.texts.enterASortOrder')"
          style="width: 100%"
        />
      </a-form-item>
      <a-form-item :label="$t('system.texts.status')" name="status">
        <a-select
          v-model:value="formState.status"
          :disabled="isPlatformSuperRole"
          :placeholder="$t('system.texts.selectAStatus')"
        >
          <a-select-option :value="1">{{ $t('system.texts.active') }}</a-select-option>
          <a-select-option :value="2">{{ $t('system.texts.disabled') }}</a-select-option>
        </a-select>
      </a-form-item>
      <a-form-item :label="$t('system.texts.dataScope')" name="dataScope">
        <a-select
          v-model:value="formState.dataScope"
          :disabled="isPlatformSuperRole"
          :placeholder="$t('system.texts.selectADataScope')"
        >
          <a-select-option :value="1">{{ $t('system.texts.allData') }}</a-select-option>
          <a-select-option :value="2">{{ $t('system.texts.thisDepartment') }}</a-select-option>
          <a-select-option :value="3">
            {{ $t('system.texts.thisDepartmentAndItsSubdepartments') }}
          </a-select-option>
          <a-select-option :value="4">{{ $t('system.texts.selfOnly') }}</a-select-option>
        </a-select>
      </a-form-item>
      <a-form-item :label="$t('system.texts.visibleDepartments')" name="deptIds">
        <a-tree-select
          v-model:value="formState.deptIds"
          :tree-data="deptTreeData"
          allow-clear
          multiple
          :placeholder="
            $t('system.texts.canAdditionallyViewDataFromSelectedDepartmentsAndTheirSubdepartments')
          "
          tree-checkable
          tree-default-expand-all
        />
      </a-form-item>
      <a-form-item :label="$t('system.texts.roleValidity')">
        <a-space direction="vertical" class="w-full">
          <a-segmented
            v-model:value="validityMode"
            :disabled="isPlatformSuperRole"
            :options="[
              { label: $t('system.texts.permanent'), value: 'permanent' },
              { label: $t('system.texts.customValidityPeriod'), value: 'limited' },
            ]"
            @change="handleValidityModeChange"
          />
          <a-range-picker
            v-if="validityMode === 'limited'"
            v-model:value="validityRange"
            :allow-empty="[true, true]"
            :disabled="isPlatformSuperRole"
            :presets="futureDateRangePresets"
            :placeholder="[
              $t('system.texts.effectiveTimeOptional'),
              $t('system.texts.expirationTimeOptional'),
            ]"
            class="w-full"
            show-time
            value-format="YYYY-MM-DD HH:mm:ss"
          />
        </a-space>
      </a-form-item>
      <a-form-item :label="$t('system.texts.fieldPermissions')" name="fieldPermissions">
        <a-table
          :scroll="{ x: 'max-content' }"
          :columns="fieldPermissionColumns"
          :data-source="fieldPermissionRows"
          :pagination="false"
          row-key="key"
          size="small"
        >
          <template #bodyCell="{ column, record: row }">
            <template v-if="column.key === 'sensitive'">
              <a-tag :color="row.sensitive ? 'orange' : 'default'">
                {{
                  row.sensitive
                    ? $t('operations.fieldPermissions.yes')
                    : $t('operations.fieldPermissions.no')
                }}
              </a-tag>
            </template>
            <template v-else-if="column.key === 'mode'">
              <a-radio-group
                :disabled="isPlatformSuperRole"
                :value="fieldMode(row)"
                button-style="solid"
                size="small"
                @change="handleFieldModeChange(row, $event.target.value)"
              >
                <a-radio-button value="hidden">
                  {{ $t('operations.fieldPermissions.hidden') }}
                </a-radio-button>
                <a-radio-button value="readonly">
                  {{ $t('operations.fieldPermissions.readonly') }}
                </a-radio-button>
                <a-radio-button value="editable">
                  {{ $t('operations.fieldPermissions.editable') }}
                </a-radio-button>
              </a-radio-group>
            </template>
          </template>
        </a-table>
      </a-form-item>
      <a-form-item :label="$t('system.texts.remarks')" name="remark">
        <a-textarea
          v-model:value="formState.remark"
          :rows="3"
          :placeholder="$t('system.texts.enterRemarks')"
        />
      </a-form-item>
      <a-form-item :label="$t('system.texts.menuPermissions')">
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

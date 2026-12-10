<script lang="ts" setup>
import type { TreeSelectProps } from 'ant-design-vue';

import type { DeptApi } from '#/api/system/dept';
import type { PostApi } from '#/api/system/post';
import type { RoleApi } from '#/api/system/role';
import type { UserApi } from '#/api/system/user';

import { computed, ref, watch } from 'vue';

import { useAccess } from '@vben/access';
import { useUserStore } from '@vben/stores';

import { message, TreeSelect } from 'ant-design-vue';

import { getDeptListApi } from '#/api/system/dept';
import { getPostListApi } from '#/api/system/post';
import { getRoleListApi } from '#/api/system/role';
import { editUserApi } from '#/api/system/user';
import DictSelect from '#/components/dict-select.vue';
import { $t } from '#/locales';
import { createFutureDateRangePresets } from '#/utils/date-picker-presets';

defineOptions({ name: 'UserEdit' });

const props = defineProps<{
  record?: UserApi.Item;
}>();
const emit = defineEmits<{
  success: [];
}>();
type ValidityMode = 'limited' | 'permanent';
type ValidityRange = [null | string, null | string];

const open = defineModel<boolean>('open', { default: false });

const futureDateRangePresets = computed(() => createFutureDateRangePresets());
const userStore = useUserStore();
const confirmLoading = ref(false);
const deptList = ref<DeptApi.Item[]>([]);
const roleList = ref<RoleApi.Item[]>([]);
const postList = ref<PostApi.Item[]>([]);
const formRef = ref();
const directoryManaged = computed(() =>
  Boolean(props.record?.identitySourceId && props.record.identitySourceId !== '0'),
);
const validityMode = ref<ValidityMode>('permanent');
const formState = ref<UserApi.EditParams>({
  avatarAttachmentId: '0',
  deptId: undefined,
  deptScopeIds: [],
  email: '',
  gender: 1,
  password: '',
  phone: '',
  postIds: '',
  realName: '',
  remark: '',
  roleIds: [],
  sort: 0,
  status: 1,
  username: '',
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

const currentIsPlatformSuperAdmin = computed(() =>
  Boolean(userStore.userInfo?.roles?.includes('superadmin')),
);
const isPlatformSuperAdmin = computed(() => Boolean(props.record?.isPlatformSuperAdmin));
const isPlatformSuperAdminLocked = computed(
  () =>
    Boolean(props.record?.isLastPlatformSuperAdmin) ||
    (isPlatformSuperAdmin.value && !currentIsPlatformSuperAdmin.value),
);

const rules = computed(() => ({
  username: [{ message: $t('system.texts.enterAUsername'), required: true, trigger: 'blur' }],
}));

function isLocalEnabledDept(item: DeptApi.Item) {
  return (!item.identitySourceId || item.identitySourceId === '0') && item.status === 1;
}

/** 构建部门树；localOnly 时目录同步的部门和停用的部门不可选。 */
function buildDeptTree(list: DeptApi.Item[], localOnly: boolean): TreeSelectProps['treeData'] {
  return list.map((item) => ({
    children: item.children ? buildDeptTree(item.children, localOnly) : [],
    disabled: localOnly && !isLocalEnabledDept(item),
    title: item.name,
    value: item.id,
  }));
}

// 本地账号的所属部门就是部门管理里的主部门，与部门管理同一规则；可见部门不受此限制。
const deptTree = computed(() => buildDeptTree(deptList.value, !directoryManaged.value));
const deptScopeTree = computed(() => buildDeptTree(deptList.value, false));

// 岗位在服务端以逗号分隔保存，界面按多选编辑。
const postIdList = computed<string[]>({
  get: () => (formState.value.postIds ? formState.value.postIds.split(',').filter(Boolean) : []),
  set: (ids) => {
    formState.value.postIds = ids.join(',');
  },
});
const { hasAccessByCodes } = useAccess();
const emptyPage = { items: [], total: 0 };

/** 只加载有查看权限的选项，缺少权限时表单照常打开。 */
async function loadOptions() {
  const [deptData, roleData, postData] = await Promise.all([
    hasAccessByCodes(['system:dept:list']) ? getDeptListApi() : Promise.resolve([]),
    hasAccessByCodes(['system:role:list'])
      ? getRoleListApi({ page: 1, pageSize: 1000 })
      : Promise.resolve(emptyPage),
    hasAccessByCodes(['system:post:list'])
      ? getPostListApi({ page: 1, pageSize: 1000 })
      : Promise.resolve(emptyPage),
  ]);
  deptList.value = deptData;
  roleList.value = roleData.items;
  postList.value = postData.items;
}

watch(open, (val) => {
  if (val) {
    resetForm();
    // 选项加载失败时请求拦截器已提示；表单已按当前记录重置，不会留着上一条记录。
    void loadOptions().catch(() => {});
  }
});

function resetForm() {
  validityMode.value =
    props.record?.validFrom || props.record?.validUntil ? 'limited' : 'permanent';
  formState.value = props.record
    ? {
        // 用户管理不换头像，原样带回；头像由本人在个人中心设置。
        avatarAttachmentId: props.record.avatarAttachmentId || '0',
        // The API returns "0" for users without a department; leave the picker empty instead.
        deptId:
          props.record.deptId && props.record.deptId !== '0' ? props.record.deptId : undefined,
        deptScopeIds: props.record.deptScopeIds || [],
        email: props.record.email,
        gender: props.record.gender,
        id: props.record.id,
        phone: props.record.phone,
        postIds: props.record.postIds,
        realName: props.record.realName,
        remark: props.record.remark,
        roleIds: props.record.roleIds || [],
        sort: props.record.sort,
        status: props.record.status,
        username: props.record.username,
        // 接口用空字符串表示不限，提交时不带这两项。
        validFrom: props.record.validFrom || undefined,
        validUntil: props.record.validUntil || undefined,
      }
    : {
        avatarAttachmentId: '0',
        deptId: undefined,
        deptScopeIds: [],
        email: '',
        gender: 1,
        password: '',
        phone: '',
        postIds: '',
        realName: '',
        remark: '',
        roleIds: [],
        sort: 0,
        status: 1,
        username: '',
        validFrom: undefined,
        validUntil: undefined,
      };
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
  } catch {
    // 校验失败时表单已在字段下方提示，不再继续保存。
    return;
  }
  try {
    if (
      validityMode.value === 'limited' &&
      !formState.value.validFrom &&
      !formState.value.validUntil
    ) {
      message.warning($t('system.texts.setAtLeastAnEffectiveTimeOrAnExpirationTime'));
      return;
    }
    confirmLoading.value = true;
    await editUserApi(formState.value);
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
    :title="record ? $t('system.texts.editUser') : $t('system.texts.addUser')"
    :width="640"
    @ok="handleOk"
  >
    <a-alert
      v-if="directoryManaged"
      class="mb-4"
      type="info"
      show-icon
      :message="$t('identity.managedProfile')"
    />
    <a-form ref="formRef" :label-col="{ span: 5 }" :model="formState" :rules="rules">
      <a-form-item :label="$t('system.texts.username')" name="username">
        <a-input
          v-model:value="formState.username"
          :disabled="!!record"
          :placeholder="$t('system.texts.enterAUsername')"
        />
      </a-form-item>
      <a-form-item v-if="!record" :label="$t('system.texts.password')" name="password">
        <a-input-password
          v-model:value="formState.password"
          :placeholder="$t('system.texts.enterAPassword')"
        />
      </a-form-item>
      <a-form-item :label="$t('system.texts.name')" name="realName">
        <a-input
          v-model:value="formState.realName"
          :disabled="directoryManaged"
          :placeholder="$t('system.texts.enterAName')"
        />
      </a-form-item>
      <a-form-item :label="$t('system.texts.gender')" name="gender">
        <DictSelect v-model:value="formState.gender" type="sys_user_gender" value-type="number" />
      </a-form-item>
      <a-form-item :label="$t('system.texts.mobileNumber')" name="phone">
        <a-input
          v-model:value="formState.phone"
          :disabled="directoryManaged"
          :placeholder="$t('system.texts.enterAMobileNumber')"
        />
      </a-form-item>
      <a-form-item :label="$t('system.texts.email')" name="email">
        <a-input
          v-model:value="formState.email"
          :disabled="directoryManaged"
          :placeholder="$t('system.texts.enterAnEmailAddress')"
        />
      </a-form-item>
      <a-form-item
        :label="$t('identity.employees.accountDepartment')"
        name="deptId"
        :extra="$t('identity.employees.accountDepartmentHelp')"
      >
        <a-tree-select
          v-model:value="formState.deptId"
          :tree-data="deptTree"
          allow-clear
          data-test="user-dept"
          :placeholder="$t('system.texts.selectADepartment')"
          tree-default-expand-all
        />
      </a-form-item>
      <a-form-item :label="$t('system.texts.role')" name="roleIds">
        <a-select
          v-model:value="formState.roleIds"
          :disabled="isPlatformSuperAdminLocked"
          mode="multiple"
          :placeholder="$t('system.texts.selectARole')"
        >
          <a-select-option
            v-for="role in roleList"
            :key="role.id"
            :disabled="
              (directoryManaged && role.isBuiltin) ||
              (role.code === 'superadmin' && !currentIsPlatformSuperAdmin)
            "
            :value="role.id"
          >
            {{ role.name }}
          </a-select-option>
        </a-select>
      </a-form-item>
      <a-form-item :label="$t('system.texts.visibleDepartments')" name="deptScopeIds">
        <a-tree-select
          v-model:value="formState.deptScopeIds"
          :tree-data="deptScopeTree"
          allow-clear
          data-test="user-dept-scope"
          multiple
          :placeholder="
            $t('system.texts.canAdditionallyViewDataFromSelectedDepartmentsAndTheirSubdepartments')
          "
          :show-checked-strategy="TreeSelect.SHOW_PARENT"
          tree-checkable
          tree-default-expand-all
        />
      </a-form-item>
      <a-form-item :label="$t('system.texts.post')" name="postIds">
        <a-select
          v-model:value="postIdList"
          mode="multiple"
          :placeholder="$t('system.texts.selectAPost')"
        >
          <a-select-option v-for="post in postList" :key="post.id" :value="String(post.id)">
            {{ post.name }}
          </a-select-option>
        </a-select>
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
        <DictSelect
          v-model:value="formState.status"
          :disabled="isPlatformSuperAdminLocked"
          :placeholder="$t('system.texts.selectAStatus')"
          type="sys_common_status"
          value-type="number"
        />
      </a-form-item>
      <a-form-item :label="$t('system.texts.accountValidity')" data-field="validityRange">
        <a-space direction="vertical" class="w-full">
          <a-segmented
            v-model:value="validityMode"
            :disabled="isPlatformSuperAdminLocked"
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
            :disabled="isPlatformSuperAdminLocked"
            :presets="futureDateRangePresets"
            :placeholder="[
              $t('system.texts.effectiveTimeOptional'),
              $t('system.texts.expirationTimeOptional'),
            ]"
            class="w-full"
            show-time
            value-format="YYYY-MM-DDTHH:mm:ssZ"
          />
        </a-space>
      </a-form-item>
      <a-form-item :label="$t('system.texts.remarks')" name="remark">
        <a-textarea
          v-model:value="formState.remark"
          :rows="3"
          :placeholder="$t('system.texts.enterRemarks')"
        />
      </a-form-item>
    </a-form>
  </a-modal>
</template>

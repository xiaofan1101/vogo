<script lang="ts" setup>
import type { TreeSelectProps } from 'ant-design-vue';

import type { DeptApi } from '#/api/system/dept';
import type { PostApi } from '#/api/system/post';
import type { RoleApi } from '#/api/system/role';
import type { UserApi } from '#/api/system/user';

import { computed, ref, watch } from 'vue';

import { useAccess } from '@vben/access';
import { IconifyIcon } from '@vben/icons';
import { useUserStore } from '@vben/stores';
import { formatDateTime } from '@vben/utils';

import { message, TreeSelect } from 'ant-design-vue';

import { getDeptListApi } from '#/api/system/dept';
import { getPostListApi } from '#/api/system/post';
import { getRoleListApi } from '#/api/system/role';
import { editUserApi } from '#/api/system/user';
import DictSelect from '#/components/dict-select.vue';
import FormDrawer from '#/components/form-drawer.vue';
import FormSection from '#/components/form-section.vue';
import { useFieldAccess } from '#/composables/use-field-access';
import { $t } from '#/locales';
import { createFutureDateRangePresets } from '#/utils/date-picker-presets';
import { joinList, withNote } from '#/utils/list-text';
import { StepUpInterrupted } from '#/utils/response-error-code';
import { validateEditorForm } from '#/utils/validate-editor-form';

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
const { canView } = useFieldAccess();
const moreOpen = ref(false);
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
  password: [
    { message: $t('system.texts.enterAPassword'), required: !props.record, trigger: 'blur' },
  ],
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

const moreFields = computed(() =>
  joinList(
    [
      canView('sort') ? $t('system.texts.sortOrder') : '',
      canView('remark') ? $t('system.texts.remarks') : '',
    ].filter(Boolean),
  ),
);

const departmentNames = computed(() => {
  const names = new Map<string, string>();
  function add(items: DeptApi.Item[]) {
    for (const item of items) {
      names.set(item.id, item.name);
      if (item.children) add(item.children);
    }
  }
  add(deptList.value);
  return names;
});

const validityText = computed(() => {
  if (!canView('validityRange')) return '';
  if (validityMode.value === 'permanent') return $t('system.texts.permanent');
  const [from, until] = validityRange.value;
  if (!from && !until) return $t('system.texts.customValidityPeriod');
  return $t('system.texts.arg0ToArg1', {
    arg0: from ? formatDateTime(from) : $t('system.texts.unlimited'),
    arg1: until ? formatDateTime(until) : $t('system.texts.unlimited'),
  });
});

// 摘要不经过 AFormItem，需独立检查每个来源字段；只显示选项名称，不回显内部 ID。
const review = computed(() => {
  const form = formState.value;
  const username = canView('username') ? form.username : '';
  const name = canView('realName') ? form.realName : '';
  const account = name && username ? withNote(name, username) : name || username;
  const dept =
    canView('deptId') && canView('deptName') && form.deptId
      ? departmentNames.value.get(form.deptId)
      : '';
  const roles =
    canView('roleIds') && canView('roleNames')
      ? joinList(
          roleList.value.filter((role) => form.roleIds?.includes(role.id)).map((role) => role.name),
        )
      : '';
  return [account, dept, roles, validityText.value].filter(Boolean).join(' · ');
});
const extraScope = computed(() => {
  if (!canView('deptScopeIds')) return '';
  const names = (formState.value.deptScopeIds ?? []).flatMap(
    (id) => departmentNames.value.get(id) || [],
  );
  return names.length > 0 ? $t('formLayout.extraScope', { names: joinList(names) }) : '';
});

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
async function loadOptions(stale: () => boolean) {
  const [deptData, roleData, postData] = await Promise.all([
    hasAccessByCodes(['system:dept:list']) ? getDeptListApi() : Promise.resolve([]),
    hasAccessByCodes(['system:role:list'])
      ? getRoleListApi({ page: 1, pageSize: 1000 })
      : Promise.resolve(emptyPage),
    hasAccessByCodes(['system:post:list'])
      ? getPostListApi({ page: 1, pageSize: 1000 })
      : Promise.resolve(emptyPage),
  ]);
  if (stale()) return;
  deptList.value = deptData;
  roleList.value = roleData.items;
  postList.value = postData.items;
}

watch(
  open,
  (val, _, onCleanup) => {
    if (val) {
      let stale = false;
      onCleanup(() => {
        stale = true;
      });
      moreOpen.value = false;
      deptList.value = [];
      postList.value = [];
      roleList.value = [];
      resetForm();
      // 选项加载失败时请求拦截器已提示；表单已按当前记录重置，不会留着上一条记录。
      void loadOptions(() => stale).catch(() => {});
    }
  },
  { immediate: true },
);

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
  if (!(await validateEditorForm(formRef.value))) return;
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
  } catch (error) {
    if (!(error instanceof StepUpInterrupted)) throw error;
  } finally {
    confirmLoading.value = false;
  }
}
</script>

<template>
  <FormDrawer
    v-model:open="open"
    :confirm-loading="confirmLoading"
    :title="record ? $t('system.texts.editUser') : $t('system.texts.addUser')"
    :icon="record ? 'lucide:user-round-pen' : 'lucide:user-round-plus'"
    :ok-text="record ? $t('formLayout.saveChanges') : $t('formLayout.createUser')"
    @ok="handleOk"
  >
    <a-alert
      v-if="directoryManaged"
      class="mb-4"
      type="info"
      show-icon
      :message="$t('identity.managedProfile')"
    />
    <a-form ref="formRef" layout="vertical" scroll-to-first-error :model="formState" :rules="rules">
      <FormSection :title="$t('formLayout.account')" icon="lucide:key-round">
        <a-form-item :label="$t('system.texts.username')" name="username">
          <a-input
            v-model:value="formState.username"
            autocomplete="off"
            :disabled="!!record"
            :placeholder="$t('system.texts.enterAUsername')"
          />
        </a-form-item>
        <a-form-item v-if="!record" :label="$t('formLayout.initialPassword')" name="password">
          <a-input-password
            autocomplete="new-password"
            v-model:value="formState.password"
            :placeholder="$t('system.texts.enterAPassword')"
          />
        </a-form-item>
      </FormSection>
      <FormSection :title="$t('formLayout.profile')" icon="lucide:user-round">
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
      </FormSection>
      <FormSection :title="$t('formLayout.organization')" icon="lucide:network">
        <a-form-item
          :label="$t('identity.employees.accountDepartment')"
          name="deptId"
          :tooltip="
            record
              ? $t('identity.employees.accountDepartmentHelp')
              : $t('formLayout.departmentHelp')
          "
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
        <a-form-item
          :tooltip="
            $t('system.texts.canAdditionallyViewDataFromSelectedDepartmentsAndTheirSubdepartments')
          "
          :label="$t('system.texts.visibleDepartments')"
          name="deptScopeIds"
        >
          <a-tree-select
            v-model:value="formState.deptScopeIds"
            :tree-data="deptScopeTree"
            allow-clear
            data-test="user-dept-scope"
            multiple
            :placeholder="$t('system.texts.selectADepartment')"
            :show-checked-strategy="TreeSelect.SHOW_PARENT"
            tree-checkable
            tree-default-expand-all
          />
        </a-form-item>
      </FormSection>
      <FormSection :title="$t('formLayout.accountSettings')" icon="lucide:settings">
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
          <a-segmented
            v-model:value="validityMode"
            class="validity-mode"
            :disabled="isPlatformSuperAdminLocked"
            :options="[
              { label: $t('system.texts.permanent'), value: 'permanent' },
              { label: $t('system.texts.customValidityPeriod'), value: 'limited' },
            ]"
            @change="handleValidityModeChange"
          />
        </a-form-item>
        <a-form-item
          v-if="validityMode === 'limited'"
          class="field-wide"
          data-field="validityRange"
        >
          <a-range-picker
            :aria-label="$t('system.texts.accountValidity')"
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
        </a-form-item>
      </FormSection>
      <template v-if="moreFields">
        <button
          class="more-toggle"
          type="button"
          :aria-expanded="moreOpen"
          @click="moreOpen = !moreOpen"
        >
          <IconifyIcon
            :icon="moreOpen ? 'lucide:chevron-down' : 'lucide:chevron-right'"
            class="size-4"
            aria-hidden="true"
          />
          {{ $t('formLayout.more') }}
          <span class="text-muted-foreground font-normal">{{ moreFields }}</span>
        </button>
        <FormSection v-show="moreOpen">
          <a-form-item :label="$t('system.texts.sortOrder')" name="sort">
            <a-input-number
              v-model:value="formState.sort"
              :min="0"
              :placeholder="$t('system.texts.enterASortOrder')"
              style="width: 100%"
            />
          </a-form-item>
          <a-form-item class="field-wide" :label="$t('system.texts.remarks')" name="remark">
            <a-textarea
              v-model:value="formState.remark"
              :rows="3"
              :placeholder="$t('system.texts.enterRemarks')"
            />
          </a-form-item>
        </FormSection>
      </template>
    </a-form>

    <aside v-if="review || extraScope" class="user-review">
      <div class="review-heading">
        <IconifyIcon
          icon="lucide:shield-check"
          class="text-primary size-5 shrink-0"
          aria-hidden="true"
        />
        {{ record ? $t('formLayout.reviewSave') : $t('formLayout.reviewCreate') }}
      </div>
      <div class="review-details">
        <div>{{ review }}</div>
        <div v-if="extraScope" class="text-primary">{{ extraScope }}</div>
      </div>
    </aside>
  </FormDrawer>
</template>

<style scoped>
.more-toggle,
.review-heading {
  display: flex;
  gap: 8px;
  align-items: center;
  font-weight: 600;
}

.validity-mode {
  max-width: 100%;
}

.validity-mode :deep(.ant-segmented-item-label) {
  padding-inline: 14px;
  white-space: normal;
}

.validity-mode :deep(.ant-segmented-item-selected) {
  color: hsl(var(--primary));
  box-shadow: inset 0 0 0 1px hsl(var(--primary));
}

.more-toggle {
  margin-block-start: 18px;
}

.user-review {
  display: flex;
  gap: 20px;
  align-items: center;
  padding: 14px 18px;
  margin-block-start: 24px;
  font-size: 16px;
  overflow-wrap: anywhere;
  background: hsl(var(--primary) / 6%);
  border: 1px solid hsl(var(--primary) / 28%);
  border-radius: 8px;
}

.review-heading {
  flex: none;
  max-width: 36%;
}

.review-details {
  padding-inline-start: 20px;
  line-height: 1.7;
  border-inline-start: 1px solid hsl(var(--primary) / 20%);
}

@media (width < 640px) {
  .user-review {
    flex-direction: column;
    gap: 8px;
    align-items: flex-start;
  }

  .review-heading {
    max-width: none;
  }

  .review-details {
    padding-inline-start: 0;
    border: none;
  }
}
</style>

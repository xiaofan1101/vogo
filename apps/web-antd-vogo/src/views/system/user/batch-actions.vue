<script setup lang="ts">
import { computed, ref } from 'vue';

import { useAccess } from '@vben/access';

import { message } from 'ant-design-vue';

import { addRoleMembersApi } from '#/api/system/role';
import { resetUserPasswordApi, setUserDeptApi } from '#/api/system/user';
import { $t } from '#/locales';
import { StepUpInterrupted } from '#/utils/response-error-code';

defineOptions({ name: 'UserBatchActions' });

const props = defineProps<{
  deptOptions: SelectOption[];
  roleOptions: SelectOption[];
  selectedIds: string[];
}>();

const emit = defineEmits<{ success: [] }>();

interface SelectOption {
  label: string;
  value: string;
}

type BatchAction = '' | 'dept' | 'password' | 'role';

const { hasAccessByCodes } = useAccess();
const canMove = computed(() => hasAccessByCodes(['system:user:edit']));
const canGrantRole = computed(() => hasAccessByCodes(['system:role:edit']));
const canResetPassword = computed(() => hasAccessByCodes(['system:user:resetPwd']));
const disabled = computed(() => props.selectedIds.length === 0);

const action = ref<BatchAction>('');
const saving = ref(false);
// 不预选部门：“未分配部门”只有全部数据范围的操作人能设置，默认选中它会让受限操作人直接被后端拒绝。
const deptId = ref<string>();
const roleId = ref<string>();
const password = ref('');
const open = computed({
  get: () => action.value !== '',
  set: (value: boolean) => {
    if (!value) action.value = '';
  },
});
const title = computed(() => {
  if (action.value === 'dept') return $t('system.texts.batchChangeDept');
  if (action.value === 'role') return $t('system.texts.batchAssignRole');
  return $t('system.texts.batchResetPassword');
});
const deptChoices = computed(() => [
  { label: $t('system.texts.unassignedDept'), value: '0' },
  ...props.deptOptions,
]);

function start(next: BatchAction) {
  deptId.value = undefined;
  roleId.value = undefined;
  password.value = '';
  action.value = next;
}

async function submitAction() {
  if (action.value === 'dept') {
    if (deptId.value === undefined) {
      message.warning($t('system.texts.selectADepartment'));
      return false;
    }
    await setUserDeptApi(props.selectedIds, deptId.value);
    return true;
  }
  if (action.value === 'role') {
    if (!roleId.value) {
      message.warning($t('system.texts.selectARole'));
      return false;
    }
    await addRoleMembersApi(roleId.value, props.selectedIds);
    return true;
  }
  if (!password.value) {
    message.warning($t('system.texts.enterANewPassword'));
    return false;
  }
  await resetUserPasswordApi(props.selectedIds, password.value);
  return true;
}

async function handleSubmit() {
  saving.value = true;
  try {
    if (!(await submitAction())) return;
    message.success($t('system.texts.batchUpdatedArg0', { arg0: props.selectedIds.length }));
    action.value = '';
    emit('success');
  } catch (error) {
    if (!(error instanceof StepUpInterrupted)) throw error;
  } finally {
    saving.value = false;
  }
}
</script>

<template>
  <div v-if="canMove || canGrantRole || canResetPassword" class="flex flex-wrap items-center gap-2">
    <a-button v-if="canMove" :disabled="disabled" @click="start('dept')">
      {{ $t('system.texts.batchChangeDept') }}
    </a-button>
    <a-button v-if="canGrantRole" :disabled="disabled" @click="start('role')">
      {{ $t('system.texts.batchAssignRole') }}
    </a-button>
    <a-button v-if="canResetPassword" :disabled="disabled" @click="start('password')">
      {{ $t('system.texts.batchResetPassword') }}
    </a-button>
    <a-modal
      centered
      v-model:open="open"
      :confirm-loading="saving"
      :title="title"
      @ok="handleSubmit"
    >
      <p class="mb-3 text-sm text-muted-foreground">
        {{ $t('system.texts.batchSelectedUsersArg0', { arg0: selectedIds.length }) }}
      </p>
      <a-form layout="vertical">
        <a-form-item v-if="action === 'dept'" :label="$t('system.texts.department')" required>
          <a-select
            v-model:value="deptId"
            :options="deptChoices"
            option-filter-prop="label"
            :placeholder="$t('system.texts.selectADepartment')"
            show-search
          />
        </a-form-item>
        <a-form-item
          v-else-if="action === 'role'"
          :extra="$t('system.texts.batchAssignRoleHelp')"
          :label="$t('system.texts.role')"
          required
        >
          <a-select
            v-model:value="roleId"
            :options="roleOptions"
            option-filter-prop="label"
            :placeholder="$t('system.texts.selectARole')"
            show-search
          />
        </a-form-item>
        <a-form-item
          v-else
          :extra="$t('system.texts.batchResetPasswordHelp')"
          :label="$t('system.texts.newPassword')"
          required
        >
          <a-input-password v-model:value="password" autocomplete="new-password" />
        </a-form-item>
      </a-form>
    </a-modal>
  </div>
</template>

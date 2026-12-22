<script lang="ts" setup>
import type { DeptApi } from '#/api/system/dept';
import type { UserOption } from '#/components/user-select.vue';

import { computed, ref, watch } from 'vue';

import { useAccess } from '@vben/access';

import { message } from 'ant-design-vue';

import { createDeptApi, updateDeptApi } from '#/api/system/dept';
import DeptTreeSelect from '#/components/dept-tree-select.vue';
import DictSelect from '#/components/dict-select.vue';
import FormDrawer from '#/components/form-drawer.vue';
import FormSection from '#/components/form-section.vue';
import UserSelect from '#/components/user-select.vue';
import { $t } from '#/locales';
import { validateEditorForm } from '#/utils/validate-editor-form';

defineOptions({ name: 'DeptEdit' });

const props = defineProps<{
  initialPid?: string;
  record?: DeptApi.Item;
}>();

const emit = defineEmits<{
  success: [];
}>();

const open = defineModel<boolean>('open', { default: false });

const NO_LEADER = '0';
const { hasAccessByCodes } = useAccess();
const canSearchUsers = computed(() => hasAccessByCodes(['system:user:list']));

const confirmLoading = ref(false);
const formRef = ref();
const formState = ref<DeptApi.EditParams>({
  name: '',
  pid: props.initialPid || '0',
  leaderUserId: NO_LEADER,
  status: 1,
  remark: '',
});

const leaderName = computed(() =>
  props.record?.leaderUserId === formState.value.leaderUserId ? props.record?.leaderUserName : '',
);
const leaderOptions = computed<UserOption[]>(() =>
  props.record && props.record.leaderUserId !== NO_LEADER
    ? [
        {
          label: props.record.leaderUserName || props.record.leaderUserId,
          value: props.record.leaderUserId,
        },
      ]
    : [],
);
// 选择框用 undefined 表示未选，接口用 '0' 表示不指定负责人。
const leaderValue = computed({
  get: () =>
    formState.value.leaderUserId === NO_LEADER ? undefined : formState.value.leaderUserId,
  set: (value: string | string[] | undefined) => {
    formState.value.leaderUserId = typeof value === 'string' && value ? value : NO_LEADER;
  },
});

const rules = computed(() => ({
  name: [{ message: $t('system.texts.enterADepartmentName'), required: true, trigger: 'blur' }],
}));

const topLevelOption = computed(() => [
  { label: $t('system.texts.topLevelDepartment'), value: '0' },
]);
// 目录同步的部门由身份源维护，不能在下面手工建部门。
const manualDept = (item: DeptApi.Item) => !item.identitySourceId || item.identitySourceId === '0';

watch(open, (val) => {
  if (val) resetForm();
});

function resetForm() {
  formState.value = props.record
    ? {
        id: props.record.id,
        leaderUserId: props.record.leaderUserId || NO_LEADER,
        name: props.record.name,
        pid: props.record.pid,
        remark: props.record.remark,
        status: props.record.status,
      }
    : {
        leaderUserId: NO_LEADER,
        name: '',
        pid: props.initialPid || '0',
        remark: '',
        status: 1,
      };
}

async function handleOk() {
  if (!(await validateEditorForm(formRef.value))) return;
  try {
    confirmLoading.value = true;
    const { id: recordId, ...writeFields } = formState.value;
    await (recordId ? updateDeptApi({ ...writeFields, id: recordId }) : createDeptApi(writeFields));
    message.success($t('system.texts.operationSuccessful'));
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
    :title="record ? $t('system.texts.editDepartment') : $t('system.texts.addDepartment')"
    @ok="handleOk"
    icon="lucide:network"
  >
    <a-form layout="vertical" ref="formRef" scroll-to-first-error :model="formState" :rules="rules">
      <FormSection>
        <a-form-item :label="$t('system.texts.parentDepartment')" name="pid">
          <!-- 只能管理本部门及以下的管理员看不到自己范围根部门的上级：上级保持不变，显示说明而不是一串编号。 -->
          <DeptTreeSelect
            v-model:value="formState.pid"
            :exclude-id="record?.id"
            :extra-options="topLevelOption"
            :missing-label="$t('system.texts.departmentOutsideDataScope')"
            :placeholder="$t('system.texts.selectAParentDepartment')"
            :selectable="manualDept"
          />
        </a-form-item>
        <a-form-item :label="$t('system.texts.departmentName')" name="name">
          <a-input
            v-model:value="formState.name"
            :placeholder="$t('system.texts.enterADepartmentName')"
          />
        </a-form-item>
        <a-form-item :label="$t('system.texts.personInCharge')" name="leaderUserId">
          <UserSelect
            v-if="canSearchUsers"
            v-model:value="leaderValue"
            :initial-options="leaderOptions"
            :placeholder="$t('system.texts.selectThePersonInCharge')"
          />
          <span v-else>{{ leaderName || '-' }}</span>
        </a-form-item>
        <a-form-item :label="$t('system.texts.status')" name="status">
          <DictSelect
            v-model:value="formState.status"
            :placeholder="$t('system.texts.selectAStatus')"
            type="sys_common_status"
            value-type="number"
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
    </a-form>
  </FormDrawer>
</template>

<script lang="ts" setup>
import type { TreeSelectProps } from 'ant-design-vue';

import type { DeptApi } from '#/api/system/dept';
import type { UserOption } from '#/components/user-select.vue';

import { computed, ref, watch } from 'vue';

import { useAccess } from '@vben/access';

import { message } from 'ant-design-vue';

import { editDeptApi, getDeptListApi } from '#/api/system/dept';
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
const deptItems = ref<DeptApi.Item[]>([]);
const formRef = ref();
const formState = ref<DeptApi.EditParams>({
  name: '',
  pid: props.initialPid || '0',
  leaderUserId: NO_LEADER,
  status: 1,
  sort: 0,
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

/** Build tree data. */
function buildTreeData(list: DeptApi.Item[]): TreeSelectProps['treeData'] {
  return list.map((item) => ({
    children: item.children ? buildTreeData(item.children) : [],
    disabled: Boolean(item.identitySourceId && item.identitySourceId !== '0'),
    title: item.name,
    value: item.id,
  }));
}

function containsDept(list: DeptApi.Item[], id: string): boolean {
  return list.some((item) => item.id === id || containsDept(item.children ?? [], id));
}

// 只能管理本部门及以下的管理员看不到自己范围根部门的上级：上级保持不变，显示说明而不是一串编号。
const deptTree = computed<TreeSelectProps['treeData']>(() => {
  const pid = props.record?.pid;
  const outside =
    pid && pid !== '0' && !containsDept(deptItems.value, pid)
      ? [{ disabled: true, title: $t('system.texts.departmentOutsideDataScope'), value: pid }]
      : [];
  return [
    {
      children: buildTreeData(deptItems.value),
      title: $t('system.texts.topLevelDepartment'),
      value: '0',
    },
    ...outside,
  ];
});

watch(open, (val) => {
  if (val) {
    resetForm();
    // 部门树加载失败时请求拦截器已提示；表单已按当前记录重置，不会留着上一条记录。
    void getDeptListApi()
      .then((data) => {
        deptItems.value = data;
      })
      .catch(() => {});
  }
});

function resetForm() {
  formState.value = props.record
    ? {
        id: props.record.id,
        leaderUserId: props.record.leaderUserId || NO_LEADER,
        name: props.record.name,
        pid: props.record.pid,
        remark: props.record.remark,
        sort: props.record.sort,
        status: props.record.status,
      }
    : {
        leaderUserId: NO_LEADER,
        name: '',
        pid: props.initialPid || '0',
        remark: '',
        sort: 0,
        status: 1,
      };
}

async function handleOk() {
  if (!(await validateEditorForm(formRef.value))) return;
  try {
    confirmLoading.value = true;
    await editDeptApi(formState.value);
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
          <a-tree-select
            v-model:value="formState.pid"
            :tree-data="deptTree"
            allow-clear
            :placeholder="$t('system.texts.selectAParentDepartment')"
            tree-default-expand-all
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

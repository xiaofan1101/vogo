<script lang="ts" setup>
import { computed, nextTick, ref, watch } from 'vue';

import { message, type TreeSelectProps } from 'ant-design-vue';

import { type DeptApi, editDeptApi, getDeptListApi } from '#/api/system/dept';
import { $t } from '#/locales';

defineOptions({ name: 'DeptEdit' });

const props = defineProps<{
  initialPid?: string;
  record?: DeptApi.Item;
}>();

const emit = defineEmits<{
  success: [];
}>();

const open = defineModel<boolean>('open', { default: false });

const confirmLoading = ref(false);
const deptTree = ref<TreeSelectProps['treeData']>([]);
const formRef = ref();
const formState = ref<DeptApi.EditParams>({
  name: '',
  pid: props.initialPid || '0',
  leader: '',
  phone: '',
  email: '',
  status: 1,
  sort: 0,
  remark: '',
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

/** Load the department tree. */
async function loadDeptTree() {
  const data = await getDeptListApi();
  deptTree.value = [
    { children: buildTreeData(data), title: $t('system.texts.topLevelDepartment'), value: '0' },
  ];
}

watch(open, async (val) => {
  if (val) {
    await loadDeptTree();
    await nextTick();
    formState.value = props.record
      ? {
          email: props.record.email,
          id: props.record.id,
          leader: props.record.leader,
          name: props.record.name,
          phone: props.record.phone,
          pid: props.record.pid,
          remark: props.record.remark,
          sort: props.record.sort,
          status: props.record.status,
        }
      : {
          email: '',
          leader: '',
          name: '',
          phone: '',
          pid: props.initialPid || '0',
          remark: '',
          sort: 0,
          status: 1,
        };
  }
});

async function handleOk() {
  try {
    await formRef.value?.validateFields();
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
  <a-modal
    v-model:open="open"
    :confirm-loading="confirmLoading"
    :title="record ? $t('system.texts.editDepartment') : $t('system.texts.addDepartment')"
    @ok="handleOk"
  >
    <a-form ref="formRef" :label-col="{ span: 5 }" :model="formState" :rules="rules">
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
      <a-form-item :label="$t('system.texts.personInCharge')" name="leader">
        <a-input
          v-model:value="formState.leader"
          :placeholder="$t('system.texts.enterThePersonInCharge')"
        />
      </a-form-item>
      <a-form-item :label="$t('system.texts.contactNumber')" name="phone">
        <a-input
          v-model:value="formState.phone"
          :placeholder="$t('system.texts.enterAContactNumber')"
        />
      </a-form-item>
      <a-form-item :label="$t('system.texts.email')" name="email">
        <a-input
          v-model:value="formState.email"
          :placeholder="$t('system.texts.enterAnEmailAddress')"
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
        <a-select v-model:value="formState.status" :placeholder="$t('system.texts.selectAStatus')">
          <a-select-option :value="1">{{ $t('system.texts.active') }}</a-select-option>
          <a-select-option :value="2">{{ $t('system.texts.disabled') }}</a-select-option>
        </a-select>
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

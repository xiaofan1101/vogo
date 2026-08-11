<script lang="ts" setup>
import { computed, nextTick, ref, watch } from 'vue';

import { useUserStore } from '@vben/stores';

import { message, type TreeSelectProps } from 'ant-design-vue';

import { type DeptApi, getDeptListApi } from '#/api/system/dept';
import { getPostListApi, type PostApi } from '#/api/system/post';
import { getRoleListApi, type RoleApi } from '#/api/system/role';
import { editUserApi, type UserApi } from '#/api/system/user';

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

const userStore = useUserStore();
const confirmLoading = ref(false);
const deptTree = ref<TreeSelectProps['treeData']>([]);
const roleList = ref<RoleApi.Item[]>([]);
const postList = ref<PostApi.Item[]>([]);
const formRef = ref();
const validityMode = ref<ValidityMode>('permanent');
const formState = ref<UserApi.EditParams>({
  avatar: '',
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

const rules = {
  username: [{ message: '请输入用户名', required: true, trigger: 'blur' }],
};

/** 构建部门树 */
function buildDeptTree(list: DeptApi.Item[]): TreeSelectProps['treeData'] {
  return list.map((item) => ({
    children: item.children ? buildDeptTree(item.children) : [],
    title: item.name,
    value: item.id,
  }));
}

/** 加载下拉数据 */
async function loadOptions() {
  const [deptData, roleData, postData] = await Promise.all([
    getDeptListApi(),
    getRoleListApi({ page: 1, pageSize: 1000 }),
    getPostListApi({ page: 1, pageSize: 1000 }),
  ]);
  deptTree.value = buildDeptTree(deptData);
  roleList.value = roleData.items;
  postList.value = postData.items;
}

watch(open, async (val) => {
  if (val) {
    await loadOptions();
    await nextTick();
    validityMode.value =
      props.record?.validFrom || props.record?.validUntil ? 'limited' : 'permanent';
    formState.value = props.record
      ? {
          avatar: props.record.avatar,
          deptId: props.record.deptId || undefined,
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
          validFrom: props.record.validFrom,
          validUntil: props.record.validUntil,
        }
      : {
          avatar: '',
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
});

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
    await editUserApi(formState.value);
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
    :title="record ? '编辑用户' : '新增用户'"
    :width="640"
    @ok="handleOk"
  >
    <a-form ref="formRef" :label-col="{ span: 5 }" :model="formState" :rules="rules">
      <a-form-item label="用户名" name="username">
        <a-input
          v-model:value="formState.username"
          :disabled="!!record"
          placeholder="请输入用户名"
        />
      </a-form-item>
      <a-form-item v-if="!record" label="密码" name="password">
        <a-input-password v-model:value="formState.password" placeholder="请输入密码" />
      </a-form-item>
      <a-form-item label="姓名" name="realName">
        <a-input v-model:value="formState.realName" placeholder="请输入姓名" />
      </a-form-item>
      <a-form-item label="性别" name="gender">
        <a-radio-group v-model:value="formState.gender">
          <a-radio :value="1">男</a-radio>
          <a-radio :value="2">女</a-radio>
        </a-radio-group>
      </a-form-item>
      <a-form-item label="手机号" name="phone">
        <a-input v-model:value="formState.phone" placeholder="请输入手机号" />
      </a-form-item>
      <a-form-item label="邮箱" name="email">
        <a-input v-model:value="formState.email" placeholder="请输入邮箱" />
      </a-form-item>
      <a-form-item label="部门" name="deptId">
        <a-tree-select
          v-model:value="formState.deptId"
          :tree-data="deptTree"
          allow-clear
          placeholder="请选择部门"
          tree-default-expand-all
        />
      </a-form-item>
      <a-form-item label="角色" name="roleIds">
        <a-select
          v-model:value="formState.roleIds"
          :disabled="isPlatformSuperAdminLocked"
          mode="multiple"
          placeholder="请选择角色"
        >
          <a-select-option
            v-for="role in roleList"
            :key="role.id"
            :disabled="role.code === 'superadmin' && !currentIsPlatformSuperAdmin"
            :value="role.id"
          >
            {{ role.name }}
          </a-select-option>
        </a-select>
      </a-form-item>
      <a-form-item label="可见部门" name="deptScopeIds">
        <a-tree-select
          v-model:value="formState.deptScopeIds"
          :tree-data="deptTree"
          allow-clear
          multiple
          placeholder="可额外查看所选部门及其子部门的数据"
          tree-checkable
          tree-default-expand-all
        />
      </a-form-item>
      <a-form-item label="岗位" name="postIds">
        <a-select v-model:value="formState.postIds" placeholder="请选择岗位">
          <a-select-option v-for="post in postList" :key="post.id" :value="String(post.id)">
            {{ post.name }}
          </a-select-option>
        </a-select>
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
          :disabled="isPlatformSuperAdminLocked"
          placeholder="请选择状态"
        >
          <a-select-option :value="1">正常</a-select-option>
          <a-select-option :value="2">停用</a-select-option>
        </a-select>
      </a-form-item>
      <a-form-item label="账号有效期">
        <a-space direction="vertical" class="w-full">
          <a-segmented
            v-model:value="validityMode"
            :disabled="isPlatformSuperAdminLocked"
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
            :disabled="isPlatformSuperAdminLocked"
            :placeholder="['生效时间（可留空）', '失效时间（可留空）']"
            class="w-full"
            show-time
            value-format="YYYY-MM-DD HH:mm:ss"
          />
        </a-space>
      </a-form-item>
      <a-form-item label="备注" name="remark">
        <a-textarea v-model:value="formState.remark" :rows="3" placeholder="请输入备注" />
      </a-form-item>
    </a-form>
  </a-modal>
</template>

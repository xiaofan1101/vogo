<script lang="ts" setup>
import { nextTick, ref, watch } from "vue";

import { message, type TreeSelectProps } from "ant-design-vue";

import { type DeptApi, getDeptListApi } from "#/api/system/dept";
import { getPostListApi, type PostApi } from "#/api/system/post";
import { getRoleListApi, type RoleApi } from "#/api/system/role";
import { editUserApi, type UserApi } from "#/api/system/user";

defineOptions({ name: "UserEdit" });

const props = defineProps<{
  record?: UserApi.Item;
}>();

const emit = defineEmits<{
  success: [];
}>();

const open = defineModel<boolean>("open", { default: false });

const confirmLoading = ref(false);
const deptTree = ref<TreeSelectProps["treeData"]>([]);
const roleList = ref<RoleApi.Item[]>([]);
const postList = ref<PostApi.Item[]>([]);
const formRef = ref();
const formState = ref<UserApi.EditParams>({
  avatar: "",
  deptId: undefined,
  deptScopeIds: [],
  email: "",
  gender: 1,
  password: "",
  phone: "",
  postIds: "",
  realName: "",
  remark: "",
  roleIds: [],
  sort: 0,
  status: 1,
  username: "",
});

const rules = {
  username: [{ message: "请输入用户名", required: true, trigger: "blur" }],
};

/** 构建部门树 */
function buildDeptTree(list: DeptApi.Item[]): TreeSelectProps["treeData"] {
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
        }
      : {
          avatar: "",
          deptId: undefined,
          deptScopeIds: [],
          email: "",
          gender: 1,
          password: "",
          phone: "",
          postIds: "",
          realName: "",
          remark: "",
          roleIds: [],
          sort: 0,
          status: 1,
          username: "",
        };
  }
});

async function handleOk() {
  try {
    await formRef.value?.validateFields();
    confirmLoading.value = true;
    await editUserApi(formState.value);
    message.success("操作成功");
    open.value = false;
    emit("success");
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
        <a-select v-model:value="formState.roleIds" mode="multiple" placeholder="请选择角色">
          <a-select-option v-for="role in roleList" :key="role.id" :value="role.id">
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
        <a-select v-model:value="formState.status" placeholder="请选择状态">
          <a-select-option :value="1">正常</a-select-option>
          <a-select-option :value="0">停用</a-select-option>
        </a-select>
      </a-form-item>
      <a-form-item label="备注" name="remark">
        <a-textarea v-model:value="formState.remark" :rows="3" placeholder="请输入备注" />
      </a-form-item>
    </a-form>
  </a-modal>
</template>

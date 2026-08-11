<script lang="ts" setup>
import { onMounted, reactive, ref } from 'vue';

import { IconifyIcon } from '@vben/icons';
import { downloadFileFromBlob } from '@vben/utils';

import { message, Modal } from 'ant-design-vue';

import {
  adjustMemberPointsApi,
  deleteMemberApi,
  editMemberApi,
  exportMembersApi,
  getMemberListApi,
  importMembersApi,
  type MemberApi,
  resetMemberPasswordApi,
  setMemberStatusApi,
} from '#/api/member/member';

defineOptions({ name: 'TenantMemberList' });

const loading = ref(false);
const saving = ref(false);
const dataSource = ref<MemberApi.MemberItem[]>([]);
const editOpen = ref(false);
const exporting = ref(false);
const importing = ref(false);
const resetOpen = ref(false);
const resetting = ref(false);
const resetPassword = ref('');
const resetTarget = ref<MemberApi.MemberItem>();
const selectedMember = ref<MemberApi.MemberItem>();
const pagination = reactive({ current: 1, pageSize: 10, total: 0 });
const searchForm = reactive({ keyword: '', status: undefined as number | undefined });
const form = reactive<MemberApi.MemberEditParams>({
  username: '',
  status: 1,
});

const columns = [
  { dataIndex: 'username', title: '账号', width: 150 },
  { dataIndex: 'nickname', title: '昵称', width: 140 },
  { dataIndex: 'phone', title: '手机号', width: 140 },
  { dataIndex: 'email', title: '邮箱', width: 180 },
  { dataIndex: 'levelName', title: '等级', width: 120 },
  { dataIndex: 'points', title: '积分', width: 100 },
  { dataIndex: 'status', title: '状态', width: 100 },
  { dataIndex: 'registerAt', title: '注册时间', width: 180 },
  { dataIndex: 'registerIp', title: '注册IP', width: 150 },
  { fixed: 'right' as const, key: 'action', title: '操作', width: 260 },
];

async function loadData() {
  loading.value = true;
  try {
    const data = await getMemberListApi({
      keyword: searchForm.keyword || undefined,
      page: pagination.current,
      pageSize: pagination.pageSize,
      status: searchForm.status,
    });
    dataSource.value = data.items;
    pagination.total = data.total;
  } finally {
    loading.value = false;
  }
}

function resetForm() {
  Object.assign(form, {
    avatar: '',
    email: '',
    gender: 0,
    id: undefined,
    levelId: 0,
    nickname: '',
    password: '',
    phone: '',
    remark: '',
    status: 1,
    username: '',
  });
}

function handleAdd() {
  resetForm();
  selectedMember.value = undefined;
  editOpen.value = true;
}

function handleEdit(record: MemberApi.MemberItem) {
  selectedMember.value = record;
  Object.assign(form, {
    avatar: record.avatar,
    email: record.email,
    gender: record.gender,
    id: record.id,
    levelId: record.levelId,
    nickname: record.nickname,
    password: '',
    phone: record.phone,
    remark: record.remark,
    status: record.status,
    username: record.username,
  });
  editOpen.value = true;
}

async function handleSave() {
  saving.value = true;
  try {
    await editMemberApi(form);
    message.success('操作成功');
    editOpen.value = false;
    await loadData();
  } finally {
    saving.value = false;
  }
}

function handleDelete(record: MemberApi.MemberItem) {
  Modal.confirm({
    content: `确定要删除会员"${record.username}"吗？`,
    title: '确认删除',
    async onOk() {
      await deleteMemberApi([record.id]);
      message.success('操作成功');
      await loadData();
    },
  });
}

async function handleStatus(record: MemberApi.MemberItem, checked: boolean) {
  await setMemberStatusApi(record.id, checked ? 1 : 2);
  record.status = checked ? 1 : 2;
  message.success('操作成功');
}

function handleResetPassword(record: MemberApi.MemberItem) {
  resetTarget.value = record;
  resetPassword.value = '';
  resetOpen.value = true;
}

async function handleResetPasswordSubmit() {
  if (!resetTarget.value || !resetPassword.value) {
    message.warning('请输入新密码');
    return;
  }
  resetting.value = true;
  try {
    await resetMemberPasswordApi(resetTarget.value.id, resetPassword.value);
    message.success('密码重置成功');
    resetOpen.value = false;
  } finally {
    resetting.value = false;
  }
}

async function handleExport() {
  exporting.value = true;
  try {
    const blob = await exportMembersApi({
      keyword: searchForm.keyword || undefined,
      status: searchForm.status,
    });
    downloadFileFromBlob({ fileName: 'members.csv', source: blob });
  } finally {
    exporting.value = false;
  }
}

async function handleImport(file: File) {
  importing.value = true;
  try {
    const result = await importMembersApi(file);
    if (result.failed > 0) {
      Modal.warning({
        content: result.errors.join('\n'),
        title: `导入完成：成功 ${result.imported} 条，失败 ${result.failed} 条`,
      });
    } else {
      message.success(`成功导入 ${result.imported} 条会员`);
    }
    await loadData();
  } finally {
    importing.value = false;
  }
  return false;
}

function handleAdjustPoints(record: MemberApi.MemberItem) {
  Modal.confirm({
    content: `给"${record.username}"增加 10 积分？`,
    title: '调整积分',
    async onOk() {
      await adjustMemberPointsApi(record.id, 10, '后台手动调整');
      message.success('操作成功');
      await loadData();
    },
  });
}

function handleTableChange(pag: any) {
  pagination.current = pag.current;
  pagination.pageSize = pag.pageSize;
  loadData();
}

function handleSearch() {
  pagination.current = 1;
  loadData();
}

function handleReset() {
  searchForm.keyword = '';
  searchForm.status = undefined;
  handleSearch();
}

onMounted(loadData);
</script>

<template>
  <div class="p-4">
    <a-card class="mb-4">
      <a-form layout="inline">
        <a-form-item label="关键字">
          <a-input
            v-model:value="searchForm.keyword"
            allow-clear
            placeholder="账号/昵称/手机/邮箱"
          />
        </a-form-item>
        <a-form-item label="状态">
          <a-select
            v-model:value="searchForm.status"
            allow-clear
            placeholder="请选择"
            style="width: 120px"
          >
            <a-select-option :value="1">正常</a-select-option>
            <a-select-option :value="2">停用</a-select-option>
          </a-select>
        </a-form-item>
        <a-form-item>
          <a-button type="primary" @click="handleSearch">搜索</a-button>
          <a-button class="ml-2" @click="handleReset">重置</a-button>
        </a-form-item>
      </a-form>
    </a-card>

    <a-card>
      <div class="mb-4 flex items-center justify-between">
        <span class="text-lg font-medium">会员列表</span>
        <div class="flex items-center gap-2">
          <a-upload
            accept=".csv,text/csv"
            :before-upload="handleImport"
            :disabled="importing"
            :show-upload-list="false"
          >
            <a-button v-access:code="'member:tenant-member:import'" :loading="importing">
              <template #icon><IconifyIcon icon="lucide:upload" /></template>
              导入
            </a-button>
          </a-upload>
          <a-button
            v-access:code="'member:tenant-member:export'"
            :loading="exporting"
            @click="handleExport"
          >
            <template #icon><IconifyIcon icon="lucide:download" /></template>
            导出
          </a-button>
          <a-button v-access:code="'member:tenant-member:add'" type="primary" @click="handleAdd">
            <template #icon><IconifyIcon icon="lucide:plus" /></template>
            新增会员
          </a-button>
        </div>
      </div>
      <a-table
        :columns="columns"
        :data-source="dataSource"
        :loading="loading"
        :pagination="{
          current: pagination.current,
          pageSize: pagination.pageSize,
          total: pagination.total,
          showSizeChanger: true,
        }"
        row-key="id"
        size="middle"
        @change="handleTableChange"
      >
        <template #bodyCell="{ column, record }">
          <template v-if="column.dataIndex === 'status'">
            <a-switch
              v-access:code="'member:tenant-member:status'"
              :checked="record.status === 1"
              @change="(checked: boolean) => handleStatus(record, checked)"
            />
          </template>
          <template v-if="column.key === 'action'">
            <a-button
              v-access:code="'member:tenant-member:edit'"
              size="small"
              type="link"
              @click="handleEdit(record)"
            >
              编辑
            </a-button>
            <a-button
              v-access:code="'member:tenant-member:points'"
              size="small"
              type="link"
              @click="handleAdjustPoints(record)"
            >
              加积分
            </a-button>
            <a-button
              v-access:code="'member:tenant-member:reset-password'"
              size="small"
              type="link"
              @click="handleResetPassword(record)"
            >
              重置密码
            </a-button>
            <a-button
              v-access:code="'member:tenant-member:delete'"
              danger
              size="small"
              type="link"
              @click="handleDelete(record)"
            >
              删除
            </a-button>
          </template>
        </template>
      </a-table>
    </a-card>

    <a-modal v-model:open="editOpen" :confirm-loading="saving" title="会员信息" @ok="handleSave">
      <a-descriptions v-if="selectedMember" :column="2" class="mb-4" size="small" bordered>
        <a-descriptions-item label="注册时间">
          {{ selectedMember.registerAt || '-' }}
        </a-descriptions-item>
        <a-descriptions-item label="注册IP">
          {{ selectedMember.registerIp || '-' }}
        </a-descriptions-item>
      </a-descriptions>
      <a-form :model="form" layout="vertical">
        <a-form-item label="账号" required>
          <a-input v-model:value="form.username" />
        </a-form-item>
        <a-form-item label="密码">
          <a-input-password
            v-model:value="form.password"
            placeholder="新增时必填，编辑留空不修改"
          />
        </a-form-item>
        <a-form-item label="昵称">
          <a-input v-model:value="form.nickname" />
        </a-form-item>
        <a-form-item label="手机号">
          <a-input v-model:value="form.phone" />
        </a-form-item>
        <a-form-item label="邮箱">
          <a-input v-model:value="form.email" />
        </a-form-item>
        <a-form-item label="状态">
          <a-radio-group v-model:value="form.status">
            <a-radio :value="1">正常</a-radio>
            <a-radio :value="2">停用</a-radio>
          </a-radio-group>
        </a-form-item>
        <a-form-item label="备注">
          <a-textarea v-model:value="form.remark" :rows="3" />
        </a-form-item>
      </a-form>
    </a-modal>

    <a-modal
      v-model:open="resetOpen"
      :confirm-loading="resetting"
      title="重置密码"
      @ok="handleResetPasswordSubmit"
    >
      <a-form layout="vertical">
        <a-form-item :label="`会员：${resetTarget?.username || ''}`">
          <a-input-password
            v-model:value="resetPassword"
            autocomplete="new-password"
            placeholder="请输入符合当前安全策略的新密码"
          />
        </a-form-item>
      </a-form>
    </a-modal>
  </div>
</template>

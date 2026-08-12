<script lang="ts" setup>
import { onBeforeUnmount, onMounted, reactive, ref } from 'vue';

import { VCropper } from '@vben/common-ui';
import { IconifyIcon } from '@vben/icons';
import { downloadFileFromBlob } from '@vben/utils';

import { message, Modal } from 'ant-design-vue';

import {
  adjustMemberPointsApi,
  deleteMemberApi,
  editMemberApi,
  exportMembersApi,
  getMemberLevelListApi,
  getMemberListApi,
  importMembersApi,
  type MemberApi,
  resetMemberPasswordApi,
  setMemberStatusApi,
  uploadMemberAvatarApi,
} from '#/api/member/member';

defineOptions({ name: 'TenantMemberList' });

const loading = ref(false);
const saving = ref(false);
const dataSource = ref<MemberApi.MemberItem[]>([]);
const editOpen = ref(false);
const exporting = ref(false);
const importing = ref(false);
const avatarCropOpen = ref(false);
const avatarCropSource = ref('');
const avatarCropperRef = ref<InstanceType<typeof VCropper> | null>(null);
const avatarCropping = ref(false);
const avatarPreviewUrl = ref('');
const avatarPreviewObjectUrl = ref('');
const pendingAvatarFile = ref<File>();
const levelList = ref<MemberApi.LevelItem[]>([]);
const pointsAdjusting = ref(false);
const pointsOpen = ref(false);
const pointsTarget = ref<MemberApi.MemberItem>();
const resetOpen = ref(false);
const resetting = ref(false);
const resetPassword = ref('');
const resetTarget = ref<MemberApi.MemberItem>();
const selectedMember = ref<MemberApi.MemberItem>();
const pagination = reactive({ current: 1, pageSize: 10, total: 0 });
const searchForm = reactive({ keyword: '', status: undefined as number | undefined });
const pointsForm = reactive({
  points: undefined as number | undefined,
  reason: '',
});
const form = reactive<MemberApi.MemberEditParams>({
  username: '',
  status: 1,
});

const columns = [
  { dataIndex: 'userId', title: '用户ID', width: 170 },
  { dataIndex: 'username', title: '账号', width: 140 },
  { dataIndex: 'nickname', title: '昵称', width: 140 },
  { dataIndex: 'realName', title: '真实姓名', width: 140 },
  { dataIndex: 'phone', title: '手机号', width: 140 },
  { dataIndex: 'email', title: '邮箱', width: 180 },
  { dataIndex: 'levelName', title: '等级', width: 120 },
  { dataIndex: 'points', title: '积分', width: 100 },
  { dataIndex: 'status', title: '状态', width: 100 },
  { dataIndex: 'lastLoginAt', title: '最后登录', width: 180 },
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

async function loadLevelOptions() {
  const data = await getMemberLevelListApi({ page: 1, pageSize: 100, status: -1 });
  levelList.value = data.items;
}

function clearAvatarCropSource() {
  if (avatarCropSource.value) {
    URL.revokeObjectURL(avatarCropSource.value);
    avatarCropSource.value = '';
  }
}

function clearPendingAvatarFile() {
  pendingAvatarFile.value = undefined;
  if (avatarPreviewObjectUrl.value) {
    URL.revokeObjectURL(avatarPreviewObjectUrl.value);
    avatarPreviewObjectUrl.value = '';
  }
}

function resetForm() {
  clearPendingAvatarFile();
  clearAvatarCropSource();
  avatarPreviewUrl.value = '';
  Object.assign(form, {
    avatarAttachmentId: undefined,
    birthday: undefined,
    email: '',
    gender: 0,
    id: undefined,
    levelId: undefined,
    nickname: '',
    password: '',
    phone: '',
    realName: '',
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
  resetForm();
  selectedMember.value = record;
  Object.assign(form, {
    avatarAttachmentId: record.avatarAttachmentId === '0' ? undefined : record.avatarAttachmentId,
    birthday: record.birthday || undefined,
    email: record.email,
    gender: record.gender,
    id: record.id,
    levelId: record.levelId === '0' ? undefined : record.levelId,
    nickname: record.nickname,
    password: '',
    phone: record.phone,
    realName: record.realName,
    remark: record.remark,
    status: record.status,
    username: record.username,
  });
  avatarPreviewUrl.value = record.avatarUrl;
  editOpen.value = true;
}

function handleEditCancel() {
  editOpen.value = false;
  resetForm();
  selectedMember.value = undefined;
}

function handleAvatarSelect(file: File) {
  const supported = /\.(?:jpe?g|png|webp)$/i.test(file.name);
  if (!supported) {
    message.warning('头像仅支持 JPG、PNG、WEBP 格式');
    return false;
  }
  if (file.size > 2 * 1024 * 1024) {
    message.warning('头像图片不能超过 2MB');
    return false;
  }
  clearAvatarCropSource();
  avatarCropSource.value = URL.createObjectURL(file);
  avatarCropOpen.value = true;
  return false;
}

function handleAvatarCropCancel() {
  avatarCropOpen.value = false;
  clearAvatarCropSource();
}

async function handleAvatarCropConfirm() {
  const cropper = avatarCropperRef.value;
  if (!cropper) return;
  avatarCropping.value = true;
  try {
    const cropped = await cropper.getCropImage('image/png', 0.92, 'blob', 512, 512);
    if (!(cropped instanceof Blob) || cropped.size === 0) {
      message.error('头像裁剪失败');
      return;
    }
    clearPendingAvatarFile();
    const file = new File([cropped], `member-avatar-${Date.now()}.png`, {
      type: 'image/png',
    });
    pendingAvatarFile.value = file;
    avatarPreviewObjectUrl.value = URL.createObjectURL(file);
    avatarPreviewUrl.value = avatarPreviewObjectUrl.value;
    form.avatarAttachmentId = undefined;
    avatarCropOpen.value = false;
    clearAvatarCropSource();
  } catch {
    message.error('头像裁剪失败');
  } finally {
    avatarCropping.value = false;
  }
}

function handleAvatarRemove() {
  clearPendingAvatarFile();
  avatarPreviewUrl.value = '';
  form.avatarAttachmentId = undefined;
}

async function handleSave() {
  if (!form.username.trim()) {
    message.warning('请输入会员账号');
    return;
  }
  if (!form.id && !form.password) {
    message.warning('请输入初始密码');
    return;
  }
  saving.value = true;
  try {
    if (pendingAvatarFile.value) {
      const uploaded = await uploadMemberAvatarApi(pendingAvatarFile.value);
      form.avatarAttachmentId = uploaded.attachmentId;
      clearPendingAvatarFile();
      avatarPreviewUrl.value = uploaded.url;
    }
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
  pointsTarget.value = record;
  pointsForm.points = undefined;
  pointsForm.reason = '';
  pointsOpen.value = true;
}

async function handleAdjustPointsSubmit() {
  if (!pointsTarget.value || !pointsForm.points || pointsForm.points < 1) {
    message.warning('请输入大于 0 的积分数量');
    return;
  }
  const reason = pointsForm.reason.trim();
  if (!reason) {
    message.warning('请输入调整原因');
    return;
  }
  pointsAdjusting.value = true;
  try {
    await adjustMemberPointsApi(pointsTarget.value.id, pointsForm.points, reason);
    message.success('积分增加成功');
    pointsOpen.value = false;
    await loadData();
  } finally {
    pointsAdjusting.value = false;
  }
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

onMounted(() => Promise.all([loadData(), loadLevelOptions()]));
onBeforeUnmount(() => {
  clearPendingAvatarFile();
  clearAvatarCropSource();
});
</script>

<template>
  <div class="p-4">
    <a-card class="mb-4">
      <a-form layout="inline">
        <a-form-item label="关键字">
          <a-input
            v-model:value="searchForm.keyword"
            allow-clear
            placeholder="用户ID/账号/姓名/手机/邮箱"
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
        :scroll="{ x: 1900 }"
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
              增加积分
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

    <a-modal
      v-model:open="editOpen"
      :confirm-loading="saving"
      :width="760"
      title="会员信息"
      @cancel="handleEditCancel"
      @ok="handleSave"
    >
      <a-descriptions v-if="selectedMember" :column="3" class="mb-4" size="small" bordered>
        <a-descriptions-item label="注册时间">
          {{ selectedMember.registerAt || '-' }}
        </a-descriptions-item>
        <a-descriptions-item label="注册IP">
          {{ selectedMember.registerIp || '-' }}
        </a-descriptions-item>
        <a-descriptions-item label="当前积分">
          {{ selectedMember.points }}
        </a-descriptions-item>
      </a-descriptions>
      <a-form :model="form" layout="vertical">
        <a-divider orientation="left" plain>账号信息</a-divider>
        <a-row :gutter="16">
          <a-col :span="12" :xs="24" :sm="12">
            <a-form-item label="用户ID" extra="租户内自动生成，创建后不可修改">
              <a-input :value="selectedMember?.userId" disabled placeholder="保存后自动生成" />
            </a-form-item>
          </a-col>
          <a-col :span="12" :xs="24" :sm="12">
            <a-form-item label="账号" required>
              <a-input v-model:value="form.username" placeholder="请输入会员账号" />
            </a-form-item>
          </a-col>
          <a-col :span="12" :xs="24" :sm="12">
            <a-form-item label="密码" :required="!selectedMember">
              <a-input-password
                v-model:value="form.password"
                placeholder="新增时必填，编辑留空不修改"
              />
            </a-form-item>
          </a-col>
          <a-col :span="12" :xs="24" :sm="12">
            <a-form-item label="状态">
              <a-radio-group v-model:value="form.status">
                <a-radio :value="1">正常</a-radio>
                <a-radio :value="2">停用</a-radio>
              </a-radio-group>
            </a-form-item>
          </a-col>
        </a-row>

        <a-divider orientation="left" plain>基础资料</a-divider>
        <a-row :gutter="16">
          <a-col :span="12" :xs="24" :sm="12">
            <a-form-item label="昵称">
              <a-input v-model:value="form.nickname" allow-clear placeholder="请输入昵称" />
            </a-form-item>
          </a-col>
          <a-col :span="12" :xs="24" :sm="12">
            <a-form-item label="真实姓名">
              <a-input v-model:value="form.realName" allow-clear placeholder="请输入真实姓名" />
            </a-form-item>
          </a-col>
          <a-col :span="12" :xs="24" :sm="12">
            <a-form-item label="性别">
              <a-radio-group v-model:value="form.gender">
                <a-radio :value="0">未知</a-radio>
                <a-radio :value="1">男</a-radio>
                <a-radio :value="2">女</a-radio>
              </a-radio-group>
            </a-form-item>
          </a-col>
          <a-col :span="12" :xs="24" :sm="12">
            <a-form-item label="出生日期">
              <a-date-picker
                v-model:value="form.birthday"
                class="w-full"
                placeholder="请选择出生日期"
                value-format="YYYY-MM-DD"
              />
            </a-form-item>
          </a-col>
          <a-col :span="12" :xs="24" :sm="12">
            <a-form-item label="手机号">
              <a-input v-model:value="form.phone" allow-clear placeholder="请输入手机号" />
            </a-form-item>
          </a-col>
          <a-col :span="12" :xs="24" :sm="12">
            <a-form-item label="邮箱">
              <a-input v-model:value="form.email" allow-clear placeholder="请输入邮箱" />
            </a-form-item>
          </a-col>
          <a-col :span="24">
            <a-form-item label="头像">
              <div class="flex w-full flex-wrap items-center gap-3">
                <a-avatar :size="64" :src="avatarPreviewUrl">
                  {{ form.nickname?.slice(0, 1) || form.username.slice(0, 1) }}
                </a-avatar>
                <a-upload
                  accept=".jpg,.jpeg,.png,.webp,image/jpeg,image/png,image/webp"
                  :before-upload="handleAvatarSelect"
                  :disabled="saving"
                  :show-upload-list="false"
                >
                  <a-button>
                    <template #icon><IconifyIcon icon="lucide:image-up" /></template>
                    {{ avatarPreviewUrl ? '更换头像' : '选择头像' }}
                  </a-button>
                </a-upload>
                <a-tooltip v-if="avatarPreviewUrl" title="移除头像">
                  <a-button danger type="text" @click="handleAvatarRemove">
                    <template #icon><IconifyIcon icon="lucide:trash-2" /></template>
                  </a-button>
                </a-tooltip>
                <span class="text-xs text-muted-foreground">JPG、PNG、WEBP，不超过 2MB</span>
              </div>
            </a-form-item>
          </a-col>
        </a-row>

        <a-divider orientation="left" plain>会员属性</a-divider>
        <a-form-item label="会员等级">
          <a-select v-model:value="form.levelId" allow-clear placeholder="请选择会员等级">
            <a-select-option
              v-for="level in levelList"
              :key="level.id"
              :disabled="level.status !== 1"
              :value="level.id"
            >
              {{ level.name }}{{ level.status === 1 ? '' : '（已停用）' }}
            </a-select-option>
          </a-select>
        </a-form-item>
        <a-form-item label="备注">
          <a-textarea
            v-model:value="form.remark"
            :maxlength="500"
            :rows="3"
            placeholder="请输入备注"
            show-count
          />
        </a-form-item>
      </a-form>
    </a-modal>

    <a-modal
      v-model:open="avatarCropOpen"
      :confirm-loading="avatarCropping"
      :width="548"
      centered
      destroy-on-close
      title="裁剪头像"
      @cancel="handleAvatarCropCancel"
      @ok="handleAvatarCropConfirm"
    >
      <VCropper
        v-if="avatarCropSource"
        ref="avatarCropperRef"
        :img="avatarCropSource"
        aspect-ratio="1:1"
        class="member-avatar-cropper"
      />
    </a-modal>

    <a-modal
      v-model:open="pointsOpen"
      :confirm-loading="pointsAdjusting"
      title="增加积分"
      @ok="handleAdjustPointsSubmit"
    >
      <a-descriptions :column="2" class="mb-4" size="small" bordered>
        <a-descriptions-item label="会员">
          {{ pointsTarget?.nickname || pointsTarget?.username || '-' }}
        </a-descriptions-item>
        <a-descriptions-item label="当前积分">
          {{ pointsTarget?.points ?? 0 }}
        </a-descriptions-item>
      </a-descriptions>
      <a-form layout="vertical">
        <a-form-item label="积分数量" required>
          <a-input-number
            v-model:value="pointsForm.points"
            :min="1"
            :precision="0"
            class="w-full"
            placeholder="请输入要增加的积分"
          />
        </a-form-item>
        <a-form-item label="调整原因" required>
          <a-textarea
            v-model:value="pointsForm.reason"
            :maxlength="255"
            :rows="3"
            placeholder="请输入调整原因"
            show-count
          />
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

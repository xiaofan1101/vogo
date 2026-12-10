<script setup lang="ts">
import type { MemberApi } from '#/api/member/member';

import { computed, onBeforeUnmount, reactive, ref } from 'vue';

import { VCropper } from '@vben/common-ui';
import { IconifyIcon } from '@vben/icons';
import { formatDateTime } from '@vben/utils';

import { message } from 'ant-design-vue';

import { editMemberApi, uploadMemberAvatarApi } from '#/api/member/member';
import { useDictOptions } from '#/composables/use-dict-options';
import { $t } from '#/locales';
import { createDatePickerPresets } from '#/utils/date-picker-presets';

defineOptions({ name: 'MemberEditor' });
const props = defineProps<{
  levelList: MemberApi.LevelItem[];
  groupList: MemberApi.GroupItem[];
  reload: () => Promise<void>;
}>();
const datePickerPresets = computed(() => createDatePickerPresets());
const statusOptions = useDictOptions(() => 'sys_common_status');
const genderOptions = useDictOptions(() => 'sys_user_gender');

const saving = ref(false);

const editOpen = ref(false);

const avatarCropOpen = ref(false);

const avatarCropSource = ref('');

const avatarCropperRef = ref<InstanceType<typeof VCropper> | null>(null);

const avatarCropping = ref(false);

const avatarPreviewUrl = ref('');

const avatarPreviewObjectUrl = ref('');

const pendingAvatarFile = ref<File>();

const selectedMember = ref<MemberApi.MemberItem>();

const form = reactive<MemberApi.MemberEditParams>({
  username: '',
  status: 1,
});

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
    groupId: undefined,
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
    groupId: record.groupId === '0' ? undefined : record.groupId,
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
    message.warning($t('member.list.avatarTypeInvalid'));
    return false;
  }
  if (file.size > 2 * 1024 * 1024) {
    message.warning($t('member.list.avatarSizeInvalid'));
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
      message.error($t('member.list.avatarCropFailed'));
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
    message.error($t('member.list.avatarCropFailed'));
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
    message.warning($t('member.list.validateAccount'));
    return;
  }
  if (!form.id && !form.password) {
    message.warning($t('member.list.validateInitialPassword'));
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
    message.success($t('member.common.operationSuccess'));
    editOpen.value = false;
    await props.reload();
  } finally {
    saving.value = false;
  }
}

onBeforeUnmount(() => {
  clearPendingAvatarFile();
  clearAvatarCropSource();
});
function open(record?: MemberApi.MemberItem) {
  if (record) handleEdit(record);
  else handleAdd();
}
defineExpose({ open });
</script>
<template>
  <a-modal
    v-model:open="editOpen"
    :confirm-loading="saving"
    :width="760"
    :title="$t('member.list.memberInfo')"
    @cancel="handleEditCancel"
    @ok="handleSave"
  >
    <a-descriptions v-if="selectedMember" :column="3" class="mb-4" size="small" bordered>
      <a-descriptions-item :label="$t('member.list.registerAt')">
        {{ formatDateTime(selectedMember.registerAt) || '-' }}
      </a-descriptions-item>
      <a-descriptions-item :label="$t('member.list.registerIp')">
        {{ selectedMember.registerIp || '-' }}
      </a-descriptions-item>
      <a-descriptions-item :label="$t('member.list.currentPoints')">
        {{ selectedMember.points }}
      </a-descriptions-item>
      <a-descriptions-item :label="$t('member.list.termsVersion')">
        {{ selectedMember.termsVersion || '-' }}
      </a-descriptions-item>
      <a-descriptions-item :label="$t('member.list.privacyVersion')">
        {{ selectedMember.privacyVersion || '-' }}
      </a-descriptions-item>
      <a-descriptions-item :label="$t('member.list.legalAcceptedAt')">
        {{ formatDateTime(selectedMember.legalAcceptedAt) || '-' }}
      </a-descriptions-item>
    </a-descriptions>
    <a-form :model="form" layout="vertical">
      <a-divider orientation="left" plain>{{ $t('member.list.accountInfo') }}</a-divider>
      <a-row :gutter="16">
        <a-col :span="12" :xs="24" :sm="12">
          <a-form-item
            :label="$t('member.list.userId')"
            :extra="$t('member.list.tenantGeneratedId')"
          >
            <a-input
              :value="selectedMember?.userId"
              disabled
              :placeholder="$t('member.list.saveGenerated')"
            />
          </a-form-item>
        </a-col>
        <a-col :span="12" :xs="24" :sm="12">
          <a-form-item :label="$t('member.list.username')" required data-field="username">
            <a-input
              v-model:value="form.username"
              :placeholder="$t('member.list.validateAccount')"
            />
          </a-form-item>
        </a-col>
        <a-col v-if="!selectedMember" :span="12" :xs="24" :sm="12">
          <a-form-item :label="$t('member.list.password')" required data-field="password">
            <a-input-password
              v-model:value="form.password"
              :placeholder="$t('member.list.passwordCreatePlaceholder')"
            />
          </a-form-item>
        </a-col>
        <a-col :span="12" :xs="24" :sm="12">
          <a-form-item :label="$t('member.common.status')" data-field="status">
            <a-radio-group v-model:value="form.status">
              <a-radio v-for="item in statusOptions" :key="item.value" :value="Number(item.value)">
                {{ item.label }}
              </a-radio>
            </a-radio-group>
          </a-form-item>
        </a-col>
      </a-row>

      <a-divider orientation="left" plain>{{ $t('member.list.basicProfile') }}</a-divider>
      <a-row :gutter="16">
        <a-col :span="12" :xs="24" :sm="12">
          <a-form-item :label="$t('member.list.nickname')" data-field="nickname">
            <a-input
              v-model:value="form.nickname"
              allow-clear
              :placeholder="$t('member.list.validateNickname')"
            />
          </a-form-item>
        </a-col>
        <a-col :span="12" :xs="24" :sm="12">
          <a-form-item :label="$t('member.list.realName')" data-field="realName">
            <a-input
              v-model:value="form.realName"
              allow-clear
              :placeholder="$t('member.list.validateRealName')"
            />
          </a-form-item>
        </a-col>
        <a-col :span="12" :xs="24" :sm="12">
          <a-form-item :label="$t('member.list.gender')" data-field="gender">
            <a-radio-group v-model:value="form.gender">
              <a-radio v-for="item in genderOptions" :key="item.value" :value="Number(item.value)">
                {{ item.label }}
              </a-radio>
            </a-radio-group>
          </a-form-item>
        </a-col>
        <a-col :span="12" :xs="24" :sm="12">
          <a-form-item :label="$t('member.list.birthday')" data-field="birthday">
            <a-date-picker
              v-model:value="form.birthday"
              :presets="datePickerPresets"
              class="w-full"
              :placeholder="$t('member.list.selectBirthday')"
              value-format="YYYY-MM-DD"
            />
          </a-form-item>
        </a-col>
        <a-col :span="12" :xs="24" :sm="12">
          <a-form-item :label="$t('member.list.phone')" data-field="phone">
            <a-input
              v-model:value="form.phone"
              allow-clear
              :placeholder="$t('member.list.validatePhone')"
            />
          </a-form-item>
        </a-col>
        <a-col :span="12" :xs="24" :sm="12">
          <a-form-item :label="$t('member.list.email')" data-field="email">
            <a-input
              v-model:value="form.email"
              allow-clear
              :placeholder="$t('member.list.validateEmail')"
            />
          </a-form-item>
        </a-col>
        <a-col :span="24">
          <a-form-item :label="$t('member.list.avatar')">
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
                  {{
                    avatarPreviewUrl
                      ? $t('member.list.changeAvatar')
                      : $t('member.list.selectAvatar')
                  }}
                </a-button>
              </a-upload>
              <a-tooltip v-if="avatarPreviewUrl" :title="$t('member.list.removeAvatar')">
                <a-button danger type="text" @click="handleAvatarRemove">
                  <template #icon><IconifyIcon icon="lucide:trash-2" /></template>
                </a-button>
              </a-tooltip>
              <span class="text-xs text-muted-foreground">{{
                $t('member.list.avatarFormats')
              }}</span>
            </div>
          </a-form-item>
        </a-col>
      </a-row>

      <a-divider orientation="left" plain>{{ $t('member.list.memberAttributes') }}</a-divider>
      <a-form-item :label="$t('member.list.level')" data-field="levelId">
        <a-select
          v-model:value="form.levelId"
          allow-clear
          :placeholder="$t('member.list.selectLevel')"
        >
          <a-select-option
            v-for="level in levelList"
            :key="level.id"
            :disabled="level.status !== 1"
            :value="level.id"
          >
            {{ level.name }}{{ level.status === 1 ? '' : $t('member.list.disabledSuffix') }}
          </a-select-option>
        </a-select>
      </a-form-item>
      <a-form-item :label="$t('operations.member.groupName')" data-field="groupId">
        <a-select
          v-model:value="form.groupId"
          allow-clear
          :placeholder="$t('operations.member.selectGroup')"
        >
          <a-select-option v-for="group in groupList" :key="group.id" :value="group.id">
            {{ group.name }}
          </a-select-option>
        </a-select>
      </a-form-item>
      <a-form-item :label="$t('member.list.remark')" data-field="remark">
        <a-textarea
          v-model:value="form.remark"
          :maxlength="500"
          :rows="3"
          :placeholder="$t('member.list.validateRemark')"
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
    :title="$t('member.list.uploadCropTitle')"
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
</template>

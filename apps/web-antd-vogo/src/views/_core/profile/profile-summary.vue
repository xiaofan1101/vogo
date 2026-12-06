<script setup lang="ts">
import type { UserApi } from '#/api/system/user';

import { computed, ref } from 'vue';

import { IconifyIcon } from '@vben/icons';
import { useUserStore } from '@vben/stores';
import { formatDate } from '@vben/utils';

import { message } from 'ant-design-vue';

import { getUserInfoApi } from '#/api';
import { setCurrentUserAvatarApi } from '#/api/system/user';
import AvatarUpload from '#/components/avatar-upload.vue';
import { $t } from '#/locales';
import { joinList } from '#/utils/list-text';

defineOptions({ name: 'ProfileSummary' });

const props = defineProps<{ profile?: UserApi.Profile }>();

/** 左侧卡片的时间精确到分钟，窄栏里放得下一行。 */
const TIME_FORMAT = 'YYYY-MM-DD HH:mm';

const userStore = useUserStore();
const saving = ref(false);

const displayName = computed(
  () => props.profile?.realName || userStore.userInfo?.realName || props.profile?.username || '',
);
const avatar = computed(() => userStore.userInfo?.avatar || '');

/** 左侧只读的账号信息；没有值时显示占位符。 */
const details = computed(() => {
  const profile = props.profile;
  return [
    { icon: 'lucide:building-2', label: $t('core.profile.dept'), value: profile?.deptName },
    {
      icon: 'lucide:briefcase',
      label: $t('core.profile.posts'),
      value: profile?.postNames?.length ? joinList(profile.postNames) : '',
    },
    {
      icon: 'lucide:log-in',
      label: $t('core.profile.lastLogin'),
      value: profile?.lastLoginAt ? formatDate(profile.lastLoginAt, TIME_FORMAT) : '',
    },
    {
      icon: 'lucide:calendar-plus',
      label: $t('core.profile.createdAt'),
      value: profile?.createdAt ? formatDate(profile.createdAt, TIME_FORMAT) : '',
    },
  ];
});

async function applyAvatar(attachmentId: string, done: string) {
  saving.value = true;
  try {
    await setCurrentUserAvatarApi(attachmentId);
    userStore.setUserInfo(await getUserInfoApi());
    message.success(done);
  } finally {
    saving.value = false;
  }
}

function handleUploaded(result: UserApi.AvatarUploadResult) {
  void applyAvatar(result.attachmentId, $t('core.profile.avatarUpdated'));
}

function handleRemove() {
  void applyAvatar('0', $t('core.profile.avatarRemoved'));
}
</script>

<template>
  <div class="flex flex-col items-center px-6 pb-5 pt-7 text-center">
    <AvatarUpload
      :disabled="saving"
      :fallback="displayName.slice(0, 1)"
      :size="96"
      :src="avatar"
      @uploaded="handleUploaded"
    />
    <a-button
      v-if="avatar"
      class="mt-2"
      size="small"
      type="link"
      :disabled="saving"
      data-test="profile-avatar-remove"
      @click="handleRemove"
    >
      {{ $t('core.profile.removeAvatar') }}
    </a-button>
    <p v-else class="mb-0 mt-2 text-xs text-muted-foreground">
      {{ $t('core.profile.avatarHint') }}
    </p>
    <h2 class="mb-0 mt-3 text-lg font-semibold leading-tight">{{ displayName }}</h2>
    <p class="mb-0 mt-1 text-sm text-muted-foreground">{{ profile?.username }}</p>
    <div v-if="profile?.roleNames?.length" class="mt-3 flex flex-wrap justify-center gap-1.5">
      <a-tag v-for="role in profile.roleNames" :key="role" class="m-0" color="processing">
        {{ role }}
      </a-tag>
    </div>
  </div>
  <dl class="m-0 border-t px-6 py-4">
    <div v-for="item in details" :key="item.label" class="flex items-start gap-3 py-2 text-sm">
      <IconifyIcon :icon="item.icon" class="mt-0.5 size-4 flex-none text-muted-foreground" />
      <dt class="flex-none whitespace-nowrap text-muted-foreground">{{ item.label }}</dt>
      <dd class="m-0 min-w-0 flex-1 break-words text-right">{{ item.value || '—' }}</dd>
    </div>
  </dl>
</template>

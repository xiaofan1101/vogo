<script lang="ts" setup>
import type { NoticeApi } from '#/api/notification-center/notice';

import { computed, watch } from 'vue';

import { useAccess } from '@vben/access';

import { getRoleListApi } from '#/api/system/role';
import DeptTreeSelect from '#/components/dept-tree-select.vue';
import { referenceOptionsResolver } from '#/composables/use-reference-labels';
import { useRemoteOptions } from '#/composables/use-remote-options';
import { $t } from '#/locales';

import { searchNoticeUsers } from './notice-users';

defineOptions({ name: 'NoticeRecipients' });

const targetType = defineModel<NoticeApi.TargetType>('targetType', { required: true });
const targetIds = defineModel<string[]>('targetIds', { required: true });

/** 角色下拉一次最多取的角色数，更多的用名称搜索。 */
const NOTICE_ROLE_PAGE_SIZE = 100;

const { hasAccessByCodes } = useAccess();
const canList = computed(() => ({
  all: true,
  depts: hasAccessByCodes(['system:dept:list']),
  roles: hasAccessByCodes(['system:role:list']),
  users: hasAccessByCodes(['system:user:list']),
}));

// 接收用户、角色先列前 100 个，输入关键字再到后端搜。
const userSearch = useRemoteOptions(
  searchNoticeUsers(),
  referenceOptionsResolver('admin_user', (item) => {
    const username = item.fields.username || item.id;
    return `${item.fields.real_name || username} (${username})`;
  }),
);
const roleSearch = useRemoteOptions(
  async (name) => {
    const data = await getRoleListApi({
      name: name || undefined,
      page: 1,
      pageSize: NOTICE_ROLE_PAGE_SIZE,
      status: 1,
    });
    return data.items.map((role) => ({ label: role.name, value: role.id }));
  },
  referenceOptionsResolver('admin_role', (item) => item.fields.name || item.id),
);
const remote = computed(() => {
  if (targetType.value === 'users') return userSearch;
  return targetType.value === 'roles' ? roleSearch : undefined;
});
const selectOptions = computed(() => remote.value?.optionsWith(targetIds.value) ?? []);

const scopeOptions = computed(() =>
  (
    [
      ['all', $t('listFilter.allUsers')],
      ['users', $t('listFilter.selectedUsers')],
      ['depts', $t('listFilter.selectedDepts')],
      ['roles', $t('listFilter.selectedRoles')],
    ] as const
  ).map(([value, label]) => ({
    disabled: !canList.value[value] && value !== targetType.value,
    label,
    value,
  })),
);

const labels = computed(() => {
  const texts: Record<NoticeApi.TargetType, { hint?: string; label: string; required: string }> = {
    all: { label: '', required: '' },
    users: {
      label: $t('system.texts.recipients'),
      required: $t('system.texts.selectRecipients'),
    },
    depts: {
      hint: $t('notification-center.recipientDeptsHint'),
      label: $t('notification-center.recipientDepts'),
      required: $t('notification-center.selectRecipientDepts'),
    },
    roles: {
      hint: $t('notification-center.recipientRolesHint'),
      label: $t('notification-center.recipientRoles'),
      required: $t('notification-center.selectRecipientRoles'),
    },
  };
  return texts[targetType.value];
});

async function loadOptions() {
  if (!remote.value || !canList.value[targetType.value]) return;
  await remote.value.search();
  await remote.value.resolve(targetIds.value);
}

/** 用户、部门、角色的编号互不通用，换了范围要重新选。 */
function changeScope(next: NoticeApi.TargetType) {
  targetType.value = next;
  targetIds.value = [];
}

watch(targetType, loadOptions, { immediate: true });
</script>

<template>
  <a-form-item class="field-wide" :label="$t('system.texts.recipientScope')" name="targetType">
    <a-segmented :value="targetType" :options="scopeOptions" @update:value="changeScope" />
  </a-form-item>
  <a-form-item
    v-if="targetType !== 'all'"
    :key="targetType"
    class="field-wide"
    :label="labels.label"
    name="targetIds"
    :extra="labels.hint"
    :rules="[{ message: labels.required, required: true, trigger: 'change', type: 'array' }]"
  >
    <DeptTreeSelect
      v-if="targetType === 'depts'"
      :value="targetIds"
      multiple
      :placeholder="labels.required"
      @update:value="(value) => (targetIds = (value as string[] | undefined) ?? [])"
    />
    <a-select
      v-else
      v-model:value="targetIds"
      :filter-option="false"
      :loading="remote?.loading.value"
      :options="selectOptions"
      mode="multiple"
      :placeholder="labels.required"
      show-search
      @search="(keyword: string) => remote?.search(keyword)"
    />
  </a-form-item>
</template>

<script lang="ts" setup>
import type { UserApi } from '#/api/system/user';

import { formatDateTime } from '@vben/utils';

import DictTag from '#/components/dict-tag.vue';
import { $t } from '#/locales';
import { joinList } from '#/utils/list-text';

defineOptions({ name: 'UserDetail' });

defineProps<{ record?: UserApi.Item }>();
const open = defineModel<boolean>('open', { default: false });

function validityText(record: UserApi.Item) {
  if (!record.validFrom && !record.validUntil) return $t('system.texts.permanent');
  return $t('system.texts.arg0ToArg1', {
    arg0: formatDateTime(record.validFrom) || $t('system.texts.unlimited'),
    arg1: formatDateTime(record.validUntil) || $t('system.texts.unlimited'),
  });
}
</script>

<template>
  <a-drawer v-model:open="open" :title="$t('system.texts.userDetails')" :width="560">
    <a-descriptions v-if="record" bordered :column="1" size="small">
      <a-descriptions-item :label="$t('system.texts.username')">
        {{ record.username }}
      </a-descriptions-item>
      <a-descriptions-item :label="$t('system.texts.name')">
        {{ record.realName || '—' }}
      </a-descriptions-item>
      <a-descriptions-item :label="$t('identity.employees.accountDepartment')">
        {{ record.deptName || $t('identity.employees.unassigned') }}
      </a-descriptions-item>
      <a-descriptions-item :label="$t('system.texts.role')">
        <a-tag v-for="name in record.roleNames ?? []" :key="name">{{ name }}</a-tag>
        <span v-if="!record.roleNames?.length">—</span>
      </a-descriptions-item>
      <a-descriptions-item :label="$t('system.texts.post')">
        {{ joinList(record.postNames ?? []) || '—' }}
      </a-descriptions-item>
      <a-descriptions-item :label="$t('system.texts.email')">
        {{ record.email || '—' }}
      </a-descriptions-item>
      <a-descriptions-item :label="$t('system.texts.mobileNumber')">
        {{ record.phone || '—' }}
      </a-descriptions-item>
      <a-descriptions-item :label="$t('system.texts.status')">
        <DictTag type="sys_common_status" :value="record.status" />
      </a-descriptions-item>
      <a-descriptions-item :label="$t('system.texts.accountValidity')">
        {{ validityText(record) }}
      </a-descriptions-item>
      <a-descriptions-item :label="$t('system.texts.accountLock')">
        {{ record.isLocked ? formatDateTime(record.lockedUntil) : '—' }}
      </a-descriptions-item>
      <a-descriptions-item :label="$t('system.texts.lastLoginAt')">
        {{ formatDateTime(record.lastLoginAt) || $t('system.texts.neverSignedIn') }}
      </a-descriptions-item>
      <a-descriptions-item :label="$t('system.texts.remarks')">
        {{ record.remark || '—' }}
      </a-descriptions-item>
      <a-descriptions-item :label="$t('system.texts.createdAt')">
        {{ formatDateTime(record.createdAt) || '—' }}
      </a-descriptions-item>
    </a-descriptions>
  </a-drawer>
</template>

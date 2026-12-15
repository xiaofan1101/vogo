<script lang="ts" setup>
import { computed } from 'vue';

import { $t } from '#/locales';
import { withNote } from '#/utils/list-text';

import { useRestoreNotice } from './restore-notice';

defineOptions({ name: 'RestoreNotice' });

const { reason, visible } = useRestoreNotice();
/** 提示文字：知道原因时在后面注明（恢复回原租户、恢复会员资料）。 */
const text = computed(() => {
  const notice = $t('tenant.maintenance.notice');
  return ['member_restore', 'restore'].includes(reason.value)
    ? withNote(notice, $t(`tenant.maintenance.reasons.${reason.value}`))
    : notice;
});
</script>

<template>
  <!-- 窄屏只留图标，悬停看全文；宽屏显示提示，过长的译文省略。 -->
  <div v-if="visible" :title="text" class="me-2 flex items-center" data-test="restore-notice">
    <a-alert banner class="!py-1" show-icon type="warning">
      <template #message>
        <span class="hidden max-w-96 truncate align-bottom xl:inline-block">
          {{ text }}
        </span>
      </template>
    </a-alert>
  </div>
</template>

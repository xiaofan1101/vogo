<script setup lang="ts">
import type { MemberApi } from '#/api/member/member';

import { reactive, ref, watch } from 'vue';

import { useUserStore } from '@vben/stores';

import { message } from 'ant-design-vue';

import { adjustMemberPointsApi } from '#/api/member/member';
import { $t } from '#/locales';

import { createPointsRequests } from '../points-request';

defineOptions({ name: 'MemberPointsDialog' });
const props = defineProps<{ record?: MemberApi.MemberItem; reload: () => Promise<void> }>();
const pointsOpen = defineModel<boolean>('open', { default: false });
const pointsRequests = createPointsRequests(sessionStorage);

const pointsUser = useUserStore();

const pointsAdjusting = ref(false);

const pointsTarget = ref<MemberApi.MemberItem>();

const pointsForm = reactive({
  points: undefined as number | undefined,
  reason: '',
});

watch(pointsOpen, (value) => {
  if (!value) return;
  pointsTarget.value = props.record;
  pointsForm.points = undefined;
  pointsForm.reason = '';
});

async function handleAdjustPointsSubmit() {
  if (pointsAdjusting.value) return;
  if (
    !pointsTarget.value ||
    !Number.isSafeInteger(pointsForm.points) ||
    !pointsForm.points ||
    pointsForm.points < 1
  ) {
    message.warning($t('member.list.validatePoints'));
    return;
  }
  const reason = pointsForm.reason.trim();
  if (!reason) {
    message.warning($t('member.list.validateReason'));
    return;
  }
  pointsAdjusting.value = true;
  try {
    const intent = { memberId: pointsTarget.value.id, points: pointsForm.points, reason };
    const scope = JSON.stringify([pointsUser.userInfo?.tenantId, pointsUser.userInfo?.userId]);
    const requestId = await pointsRequests.prepare(scope, intent);
    await adjustMemberPointsApi(intent.memberId, intent.points, intent.reason, requestId);
    await pointsRequests.complete(scope, intent);
    message.success($t('member.list.pointsIncreaseSuccess'));
    pointsOpen.value = false;
    await props.reload();
  } finally {
    pointsAdjusting.value = false;
  }
}
</script>
<template>
  <a-modal
    centered
    v-model:open="pointsOpen"
    :confirm-loading="pointsAdjusting"
    :closable="!pointsAdjusting"
    :mask-closable="false"
    :keyboard="!pointsAdjusting"
    :cancel-button-props="{ disabled: pointsAdjusting }"
    :title="$t('member.list.addPoints')"
    @ok="handleAdjustPointsSubmit"
  >
    <a-descriptions :column="2" class="mb-4" size="small" bordered>
      <a-descriptions-item :label="$t('member.list.member')">
        {{ pointsTarget?.nickname || pointsTarget?.username || '-' }}
      </a-descriptions-item>
      <a-descriptions-item :label="$t('member.list.currentPoints')">
        {{ pointsTarget?.points ?? 0 }}
      </a-descriptions-item>
    </a-descriptions>
    <a-form layout="vertical">
      <a-form-item :label="$t('member.list.points')" required>
        <a-input-number
          v-model:value="pointsForm.points"
          :disabled="pointsAdjusting"
          :min="1"
          :precision="0"
          class="w-full"
          :placeholder="$t('member.list.pointsPlaceholder')"
        />
      </a-form-item>
      <a-form-item :label="$t('member.list.adjustReason')" required>
        <a-textarea
          v-model:value="pointsForm.reason"
          :disabled="pointsAdjusting"
          :maxlength="255"
          :rows="3"
          :placeholder="$t('member.list.validateReason')"
          show-count
        />
      </a-form-item>
    </a-form>
  </a-modal>
</template>

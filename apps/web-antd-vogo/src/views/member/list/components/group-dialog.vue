<script setup lang="ts">
import type { MemberApi } from '#/api/member/member';

import { ref } from 'vue';

import { message } from 'ant-design-vue';

import { setMembersGroupApi } from '#/api/member/member';
import { $t } from '#/locales';

defineOptions({ name: 'MemberGroupDialog' });
const props = defineProps<{
  groupList: MemberApi.GroupItem[];
  selectedIds: string[];
  reload: () => Promise<void>;
}>();
const groupOpen = ref(false);

const groupSaving = ref(false);

const selectedGroupId = ref<string>();

function handleBulkGroup() {
  selectedGroupId.value = undefined;
  groupOpen.value = true;
}

async function handleBulkGroupSubmit() {
  groupSaving.value = true;
  try {
    await setMembersGroupApi(props.selectedIds, selectedGroupId.value);
    message.success($t('operations.common.operationSuccess'));
    groupOpen.value = false;
    await props.reload();
  } finally {
    groupSaving.value = false;
  }
}

defineExpose({ open: handleBulkGroup });
</script>
<template>
  <a-modal
    centered
    v-model:open="groupOpen"
    :confirm-loading="groupSaving"
    :title="$t('operations.member.bulkSetGroup')"
    @ok="handleBulkGroupSubmit"
  >
    <a-alert
      class="mb-4"
      :message="$t('operations.member.selectedMembers', { count: selectedIds.length })"
      show-icon
      type="info"
    />
    <a-select
      v-model:value="selectedGroupId"
      allow-clear
      class="w-full"
      :placeholder="$t('operations.member.noGroupHint')"
    >
      <a-select-option v-for="group in groupList" :key="group.id" :value="group.id">
        {{ group.name }}
      </a-select-option>
    </a-select>
  </a-modal>
</template>

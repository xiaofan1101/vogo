<script lang="ts" setup>
import { computed, onMounted, reactive, ref } from 'vue';

import { getMemberCheckinListApi, type MemberApi } from '#/api/member/member';
import { $t } from '#/locales';
import { createDatePickerPresets } from '#/utils/date-picker-presets';

defineOptions({ name: 'TenantMemberCheckin' });

const datePickerPresets = computed(() => createDatePickerPresets());
const loading = ref(false);
const rows = ref<MemberApi.CheckinItem[]>([]);
const pagination = reactive({ current: 1, pageSize: 20, total: 0 });
const search = reactive({ beginDate: '', endDate: '', memberId: '' });
const columns = computed(() => [
  { dataIndex: 'memberId', title: $t('operations.member.memberId'), width: 170 },
  { dataIndex: 'username', title: $t('operations.member.username'), width: 160 },
  { dataIndex: 'checkinDate', title: $t('operations.member.checkinDate'), width: 140 },
  { dataIndex: 'rewardPoints', title: $t('operations.member.rewardPoints'), width: 120 },
  { dataIndex: 'createdAt', title: $t('operations.common.createdAt'), width: 180 },
]);

async function loadData() {
  loading.value = true;
  try {
    const data = await getMemberCheckinListApi({
      ...search,
      page: pagination.current,
      pageSize: pagination.pageSize,
    });
    rows.value = data.items;
    pagination.total = data.total;
  } finally {
    loading.value = false;
  }
}

onMounted(loadData);
</script>

<template>
  <div v-access:code="'member:checkin:list'" class="p-4">
    <a-card :title="$t('operations.member.checkinTitle')">
      <a-space class="mb-4" wrap>
        <a-input
          v-model:value="search.memberId"
          :placeholder="$t('operations.member.memberId')"
          allow-clear
        />
        <a-date-picker
          v-model:value="search.beginDate"
          :presets="datePickerPresets"
          :placeholder="$t('operations.common.beginDate')"
          value-format="YYYY-MM-DD"
        />
        <a-date-picker
          v-model:value="search.endDate"
          :presets="datePickerPresets"
          :placeholder="$t('operations.common.endDate')"
          value-format="YYYY-MM-DD"
        />
        <a-button
          @click="
            pagination.current = 1;
            loadData();
          "
        >
          {{ $t('operations.common.search') }}
        </a-button>
        <a-button :loading="loading" @click="loadData">
          {{ $t('operations.common.refresh') }}
        </a-button>
      </a-space>
      <a-table
        :scroll="{ x: 'max-content' }"
        :columns="columns"
        :data-source="rows"
        :loading="loading"
        :pagination="pagination"
        row-key="id"
        @change="
          (page: any) => {
            pagination.current = page.current || 1;
            loadData();
          }
        "
      />
    </a-card>
  </div>
</template>

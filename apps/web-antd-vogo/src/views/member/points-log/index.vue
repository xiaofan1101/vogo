<script lang="ts" setup>
import { computed, onMounted, reactive, ref } from 'vue';

import { getMemberPointsLogApi, type MemberApi } from '#/api/member/member';
import { $t } from '#/locales';

defineOptions({ name: 'TenantMemberPointsLog' });

const loading = ref(false);
const dataSource = ref<MemberApi.PointsLogItem[]>([]);
const pagination = reactive({ current: 1, pageSize: 10, total: 0 });
const searchForm = reactive({ memberId: undefined as number | undefined });

const columns = computed(() => [
  { dataIndex: 'username', title: $t('member.pointsLog.memberAccount'), width: 160 },
  { dataIndex: 'changeType', title: $t('member.pointsLog.type'), width: 120 },
  { dataIndex: 'points', title: $t('member.pointsLog.changedPoints'), width: 120 },
  { dataIndex: 'balance', title: $t('member.pointsLog.balance'), width: 120 },
  { dataIndex: 'reason', title: $t('member.pointsLog.reason'), width: 260 },
  { dataIndex: 'createdAt', title: $t('operations.member.changedAt'), width: 180 },
]);

async function loadData() {
  loading.value = true;
  try {
    const data = await getMemberPointsLogApi({
      memberId: searchForm.memberId,
      page: pagination.current,
      pageSize: pagination.pageSize,
    });
    dataSource.value = data.items;
    pagination.total = data.total;
  } finally {
    loading.value = false;
  }
}

function handleSearch() {
  pagination.current = 1;
  loadData();
}

function handleTableChange(pag: any) {
  pagination.current = pag.current;
  pagination.pageSize = pag.pageSize;
  loadData();
}

onMounted(loadData);
</script>

<template>
  <div class="p-4">
    <a-card class="mb-4">
      <a-form layout="inline">
        <a-form-item :label="$t('member.pointsLog.memberId')">
          <a-input-number
            v-model:value="searchForm.memberId"
            :min="1"
            :placeholder="$t('member.pointsLog.memberId')"
          />
        </a-form-item>
        <a-form-item>
          <a-button type="primary" @click="handleSearch">{{ $t('member.common.search') }}</a-button>
        </a-form-item>
      </a-form>
    </a-card>
    <a-card :title="$t('member.pointsLog.title')">
      <a-table
        :scroll="{ x: 'max-content' }"
        :columns="columns"
        :data-source="dataSource"
        :loading="loading"
        :pagination="{
          current: pagination.current,
          pageSize: pagination.pageSize,
          total: pagination.total,
        }"
        row-key="id"
        size="middle"
        @change="handleTableChange"
      />
    </a-card>
  </div>
</template>

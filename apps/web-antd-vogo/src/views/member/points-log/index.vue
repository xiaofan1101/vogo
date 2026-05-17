<script lang="ts" setup>
import { onMounted, reactive, ref } from "vue";

import { getMemberPointsLogApi, type MemberApi } from "#/api/member/member";

defineOptions({ name: "TenantMemberPointsLog" });

const loading = ref(false);
const dataSource = ref<MemberApi.PointsLogItem[]>([]);
const pagination = reactive({ current: 1, pageSize: 10, total: 0 });
const searchForm = reactive({ memberId: undefined as number | undefined });

const columns = [
  { dataIndex: "username", title: "会员账号", width: 160 },
  { dataIndex: "changeType", title: "类型", width: 120 },
  { dataIndex: "points", title: "变动积分", width: 120 },
  { dataIndex: "balance", title: "余额", width: 120 },
  { dataIndex: "reason", title: "原因" },
  { dataIndex: "createdAt", title: "创建时间", width: 180 },
];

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
        <a-form-item label="会员ID">
          <a-input-number v-model:value="searchForm.memberId" :min="1" placeholder="会员ID" />
        </a-form-item>
        <a-form-item>
          <a-button type="primary" @click="handleSearch">搜索</a-button>
        </a-form-item>
      </a-form>
    </a-card>
    <a-card title="积分流水">
      <a-table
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

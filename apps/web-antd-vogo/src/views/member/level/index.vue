<script lang="ts" setup>
import { onMounted, reactive, ref } from "vue";

import { message, Modal } from "ant-design-vue";

import {
  deleteMemberLevelApi,
  editMemberLevelApi,
  getMemberLevelListApi,
  type MemberApi,
} from "#/api/member/member";

defineOptions({ name: "TenantMemberLevel" });

const loading = ref(false);
const saving = ref(false);
const editOpen = ref(false);
const dataSource = ref<MemberApi.LevelItem[]>([]);
const pagination = reactive({ current: 1, pageSize: 10, total: 0 });
const form = reactive<MemberApi.LevelEditParams>({
  code: "",
  discount: 1,
  name: "",
  pointsMin: 0,
  sort: 0,
  status: 1,
});

const columns = [
  { dataIndex: "name", title: "等级名称" },
  { dataIndex: "code", title: "编码", width: 140 },
  { dataIndex: "pointsMin", title: "最低积分", width: 120 },
  { dataIndex: "discount", title: "折扣", width: 100 },
  { dataIndex: "status", title: "状态", width: 100 },
  { dataIndex: "sort", title: "排序", width: 80 },
  { fixed: "right" as const, key: "action", title: "操作", width: 150 },
];

async function loadData() {
  loading.value = true;
  try {
    const data = await getMemberLevelListApi({
      page: pagination.current,
      pageSize: pagination.pageSize,
    });
    dataSource.value = data.items;
    pagination.total = data.total;
  } finally {
    loading.value = false;
  }
}

function resetForm() {
  Object.assign(form, {
    code: "",
    discount: 1,
    id: undefined,
    name: "",
    pointsMin: 0,
    remark: "",
    sort: 0,
    status: 1,
  });
}

function handleAdd() {
  resetForm();
  editOpen.value = true;
}

function handleEdit(record: MemberApi.LevelItem) {
  Object.assign(form, record);
  editOpen.value = true;
}

async function handleSave() {
  saving.value = true;
  try {
    await editMemberLevelApi(form);
    message.success("操作成功");
    editOpen.value = false;
    await loadData();
  } finally {
    saving.value = false;
  }
}

function handleDelete(record: MemberApi.LevelItem) {
  Modal.confirm({
    content: `确定要删除等级"${record.name}"吗？`,
    title: "确认删除",
    async onOk() {
      await deleteMemberLevelApi([record.id]);
      message.success("操作成功");
      await loadData();
    },
  });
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
    <a-card>
      <div class="mb-4 flex items-center justify-between">
        <span class="text-lg font-medium">会员等级</span>
        <a-button type="primary" @click="handleAdd">新增等级</a-button>
      </div>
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
      >
        <template #bodyCell="{ column, record }">
          <template v-if="column.dataIndex === 'status'">
            <a-tag :color="record.status === 1 ? 'green' : 'red'">
              {{ record.status === 1 ? "正常" : "停用" }}
            </a-tag>
          </template>
          <template v-if="column.key === 'action'">
            <a-button size="small" type="link" @click="handleEdit(record)">编辑</a-button>
            <a-button danger size="small" type="link" @click="handleDelete(record)">删除</a-button>
          </template>
        </template>
      </a-table>
    </a-card>

    <a-modal v-model:open="editOpen" :confirm-loading="saving" title="会员等级" @ok="handleSave">
      <a-form :model="form" layout="vertical">
        <a-form-item label="等级名称" required>
          <a-input v-model:value="form.name" />
        </a-form-item>
        <a-form-item label="编码" required>
          <a-input v-model:value="form.code" />
        </a-form-item>
        <a-form-item label="最低积分">
          <a-input-number v-model:value="form.pointsMin" class="w-full" :min="0" />
        </a-form-item>
        <a-form-item label="折扣">
          <a-input-number
            v-model:value="form.discount"
            class="w-full"
            :min="0"
            :max="1"
            :step="0.01"
          />
        </a-form-item>
        <a-form-item label="状态">
          <a-radio-group v-model:value="form.status">
            <a-radio :value="1">正常</a-radio>
            <a-radio :value="0">停用</a-radio>
          </a-radio-group>
        </a-form-item>
      </a-form>
    </a-modal>
  </div>
</template>

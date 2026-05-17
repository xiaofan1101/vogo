<script lang="ts" setup>
import { onMounted, reactive, ref } from "vue";

import { message, Modal } from "ant-design-vue";

import {
  type CmsApi,
  deleteCmsCategoryApi,
  editCmsCategoryApi,
  getCmsCategoryListApi,
} from "#/api/cms/cms";

defineOptions({ name: "CmsCategory" });

const loading = ref(false);
const saving = ref(false);
const editOpen = ref(false);
const dataSource = ref<CmsApi.CategoryItem[]>([]);
const pagination = reactive({ current: 1, pageSize: 10, total: 0 });
const searchForm = reactive({ keyword: "" });
const form = reactive<CmsApi.CategoryEditParams>({
  name: "",
  sort: 0,
  status: 1,
  type: "article",
});

const columns = [
  { dataIndex: "name", title: "分类名称" },
  { dataIndex: "slug", title: "Slug", width: 180 },
  { dataIndex: "type", title: "类型", width: 120 },
  { dataIndex: "status", title: "状态", width: 100 },
  { dataIndex: "sort", title: "排序", width: 80 },
  { fixed: "right" as const, key: "action", title: "操作", width: 150 },
];

async function loadData() {
  loading.value = true;
  try {
    const data = await getCmsCategoryListApi({
      keyword: searchForm.keyword || undefined,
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
    id: undefined,
    name: "",
    pid: 0,
    remark: "",
    slug: "",
    sort: 0,
    status: 1,
    type: "article",
  });
}

function handleAdd() {
  resetForm();
  editOpen.value = true;
}

function handleEdit(record: CmsApi.CategoryItem) {
  Object.assign(form, record);
  editOpen.value = true;
}

async function handleSave() {
  saving.value = true;
  try {
    await editCmsCategoryApi(form);
    message.success("操作成功");
    editOpen.value = false;
    await loadData();
  } finally {
    saving.value = false;
  }
}

function handleDelete(record: CmsApi.CategoryItem) {
  Modal.confirm({
    content: `确定要删除分类"${record.name}"吗？`,
    title: "确认删除",
    async onOk() {
      await deleteCmsCategoryApi([record.id]);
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
    <a-card class="mb-4">
      <a-form layout="inline">
        <a-form-item label="关键字">
          <a-input v-model:value="searchForm.keyword" allow-clear placeholder="分类名称/Slug" />
        </a-form-item>
        <a-form-item>
          <a-button type="primary" @click="loadData">搜索</a-button>
        </a-form-item>
      </a-form>
    </a-card>
    <a-card>
      <div class="mb-4 flex items-center justify-between">
        <span class="text-lg font-medium">内容分类</span>
        <a-button type="primary" @click="handleAdd">新增分类</a-button>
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

    <a-modal v-model:open="editOpen" :confirm-loading="saving" title="内容分类" @ok="handleSave">
      <a-form :model="form" layout="vertical">
        <a-form-item label="分类名称" required>
          <a-input v-model:value="form.name" />
        </a-form-item>
        <a-form-item label="Slug">
          <a-input v-model:value="form.slug" placeholder="留空按名称生成" />
        </a-form-item>
        <a-form-item label="类型">
          <a-input v-model:value="form.type" />
        </a-form-item>
        <a-form-item label="排序">
          <a-input-number v-model:value="form.sort" class="w-full" />
        </a-form-item>
      </a-form>
    </a-modal>
  </div>
</template>

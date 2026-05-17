<script lang="ts" setup>
import { onMounted, reactive, ref } from "vue";

import { message, Modal } from "ant-design-vue";

import {
  type CmsApi,
  deleteCmsArticleApi,
  editCmsArticleApi,
  getCmsArticleListApi,
  setCmsArticleStatusApi,
} from "#/api/cms/cms";

defineOptions({ name: "CmsArticle" });

const loading = ref(false);
const saving = ref(false);
const editOpen = ref(false);
const dataSource = ref<CmsApi.ArticleItem[]>([]);
const pagination = reactive({ current: 1, pageSize: 10, total: 0 });
const searchForm = reactive({ keyword: "", status: undefined as number | undefined });
const form = reactive<CmsApi.ArticleEditParams>({
  content: "",
  status: 0,
  title: "",
  type: "article",
});

const columns = [
  { dataIndex: "title", title: "标题" },
  { dataIndex: "type", title: "类型", width: 120 },
  { dataIndex: "status", title: "状态", width: 100 },
  { dataIndex: "publishedAt", title: "发布时间", width: 180 },
  { dataIndex: "createdAt", title: "创建时间", width: 180 },
  { fixed: "right" as const, key: "action", title: "操作", width: 190 },
];

async function loadData() {
  loading.value = true;
  try {
    const data = await getCmsArticleListApi({
      keyword: searchForm.keyword || undefined,
      page: pagination.current,
      pageSize: pagination.pageSize,
      status: searchForm.status,
    });
    dataSource.value = data.items;
    pagination.total = data.total;
  } finally {
    loading.value = false;
  }
}

function resetForm() {
  Object.assign(form, {
    categoryId: 0,
    content: "",
    cover: "",
    id: undefined,
    seoDescription: "",
    seoKeywords: "",
    seoTitle: "",
    slug: "",
    sort: 0,
    status: 0,
    summary: "",
    title: "",
    type: "article",
  });
}

function handleAdd() {
  resetForm();
  editOpen.value = true;
}

function handleEdit(record: CmsApi.ArticleItem) {
  Object.assign(form, record);
  editOpen.value = true;
}

async function handleSave() {
  saving.value = true;
  try {
    await editCmsArticleApi(form);
    message.success("操作成功");
    editOpen.value = false;
    await loadData();
  } finally {
    saving.value = false;
  }
}

function handleDelete(record: CmsApi.ArticleItem) {
  Modal.confirm({
    content: `确定要删除文章"${record.title}"吗？`,
    title: "确认删除",
    async onOk() {
      await deleteCmsArticleApi([record.id]);
      message.success("操作成功");
      await loadData();
    },
  });
}

async function handlePublish(record: CmsApi.ArticleItem) {
  await setCmsArticleStatusApi(record.id, record.status === 1 ? 2 : 1);
  message.success("操作成功");
  await loadData();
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
          <a-input v-model:value="searchForm.keyword" allow-clear placeholder="标题/摘要" />
        </a-form-item>
        <a-form-item label="状态">
          <a-select v-model:value="searchForm.status" allow-clear style="width: 120px">
            <a-select-option :value="0">草稿</a-select-option>
            <a-select-option :value="1">已发布</a-select-option>
            <a-select-option :value="2">已下线</a-select-option>
          </a-select>
        </a-form-item>
        <a-form-item>
          <a-button type="primary" @click="loadData">搜索</a-button>
        </a-form-item>
      </a-form>
    </a-card>
    <a-card>
      <div class="mb-4 flex items-center justify-between">
        <span class="text-lg font-medium">文章管理</span>
        <a-button type="primary" @click="handleAdd">新增文章</a-button>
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
            <a-tag
              :color="record.status === 1 ? 'green' : record.status === 2 ? 'orange' : 'default'"
            >
              {{ record.status === 1 ? "已发布" : record.status === 2 ? "已下线" : "草稿" }}
            </a-tag>
          </template>
          <template v-if="column.key === 'action'">
            <a-button size="small" type="link" @click="handleEdit(record)">编辑</a-button>
            <a-button size="small" type="link" @click="handlePublish(record)">
              {{ record.status === 1 ? "下线" : "发布" }}
            </a-button>
            <a-button danger size="small" type="link" @click="handleDelete(record)">删除</a-button>
          </template>
        </template>
      </a-table>
    </a-card>

    <a-modal
      v-model:open="editOpen"
      :confirm-loading="saving"
      title="文章"
      width="760px"
      @ok="handleSave"
    >
      <a-form :model="form" layout="vertical">
        <a-form-item label="标题" required>
          <a-input v-model:value="form.title" />
        </a-form-item>
        <a-form-item label="Slug">
          <a-input v-model:value="form.slug" placeholder="留空按标题生成" />
        </a-form-item>
        <a-form-item label="摘要">
          <a-textarea v-model:value="form.summary" :rows="2" />
        </a-form-item>
        <a-form-item label="正文">
          <a-textarea v-model:value="form.content" :rows="8" />
        </a-form-item>
        <a-form-item label="封面">
          <a-input v-model:value="form.cover" />
        </a-form-item>
        <a-form-item label="状态">
          <a-radio-group v-model:value="form.status">
            <a-radio :value="0">草稿</a-radio>
            <a-radio :value="1">发布</a-radio>
            <a-radio :value="2">下线</a-radio>
          </a-radio-group>
        </a-form-item>
      </a-form>
    </a-modal>
  </div>
</template>

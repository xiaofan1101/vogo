<script lang="ts" setup>
import { onMounted, reactive, ref } from "vue";

import { message, Modal } from "ant-design-vue";

import { type CmsApi, deleteCmsBlockApi, editCmsBlockApi, getCmsBlockListApi } from "#/api/cms/cms";

defineOptions({ name: "CmsBlock" });

const loading = ref(false);
const saving = ref(false);
const editOpen = ref(false);
const dataSource = ref<CmsApi.BlockItem[]>([]);
const pagination = reactive({ current: 1, pageSize: 10, total: 0 });
const searchForm = reactive({ keyword: "", pageSlug: "home" });
const form = reactive<CmsApi.BlockEditParams>({
  code: "",
  pageSlug: "home",
  status: 1,
  title: "",
});

const columns = [
  { dataIndex: "pageSlug", title: "页面", width: 120 },
  { dataIndex: "code", title: "区块编码", width: 160 },
  { dataIndex: "title", title: "标题" },
  { dataIndex: "subtitle", title: "副标题" },
  { dataIndex: "status", title: "状态", width: 100 },
  { dataIndex: "sort", title: "排序", width: 80 },
  { fixed: "right" as const, key: "action", title: "操作", width: 150 },
];

async function loadData() {
  loading.value = true;
  try {
    const data = await getCmsBlockListApi({
      keyword: searchForm.keyword || undefined,
      page: pagination.current,
      pageSize: pagination.pageSize,
      pageSlug: searchForm.pageSlug || undefined,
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
    content: "",
    id: undefined,
    image: "",
    linkUrl: "",
    pageSlug: "home",
    sort: 0,
    status: 1,
    subtitle: "",
    title: "",
  });
}

function handleAdd() {
  resetForm();
  editOpen.value = true;
}

function handleEdit(record: CmsApi.BlockItem) {
  Object.assign(form, record);
  editOpen.value = true;
}

async function handleSave() {
  saving.value = true;
  try {
    await editCmsBlockApi(form);
    message.success("操作成功");
    editOpen.value = false;
    await loadData();
  } finally {
    saving.value = false;
  }
}

function handleDelete(record: CmsApi.BlockItem) {
  Modal.confirm({
    content: `确定要删除区块"${record.title}"吗？`,
    title: "确认删除",
    async onOk() {
      await deleteCmsBlockApi([record.id]);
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
        <a-form-item label="页面">
          <a-input v-model:value="searchForm.pageSlug" placeholder="home" />
        </a-form-item>
        <a-form-item label="关键字">
          <a-input v-model:value="searchForm.keyword" allow-clear placeholder="标题/编码" />
        </a-form-item>
        <a-form-item>
          <a-button type="primary" @click="loadData">搜索</a-button>
        </a-form-item>
      </a-form>
    </a-card>
    <a-card>
      <div class="mb-4 flex items-center justify-between">
        <span class="text-lg font-medium">页面区块</span>
        <a-button type="primary" @click="handleAdd">新增区块</a-button>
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

    <a-modal
      v-model:open="editOpen"
      :confirm-loading="saving"
      title="页面区块"
      width="720px"
      @ok="handleSave"
    >
      <a-form :model="form" layout="vertical">
        <a-form-item label="页面">
          <a-input v-model:value="form.pageSlug" />
        </a-form-item>
        <a-form-item label="区块编码" required>
          <a-input v-model:value="form.code" />
        </a-form-item>
        <a-form-item label="标题" required>
          <a-input v-model:value="form.title" />
        </a-form-item>
        <a-form-item label="副标题">
          <a-input v-model:value="form.subtitle" />
        </a-form-item>
        <a-form-item label="内容">
          <a-textarea v-model:value="form.content" :rows="4" />
        </a-form-item>
        <a-form-item label="图片">
          <a-input v-model:value="form.image" />
        </a-form-item>
        <a-form-item label="链接">
          <a-input v-model:value="form.linkUrl" />
        </a-form-item>
      </a-form>
    </a-modal>
  </div>
</template>

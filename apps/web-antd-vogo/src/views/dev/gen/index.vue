<script lang="ts" setup>
import { onMounted, reactive, ref } from "vue";
import { useRouter } from "vue-router";

import { message, Modal } from "ant-design-vue";

import {
  deleteGenCodesApi,
  editGenCodesApi,
  type GenApi,
  getGenCodesListApi,
  getGenSelectsApi,
  getGenTableListApi,
} from "#/api/dev/gen";

defineOptions({ name: "CodeGenerator" });

const router = useRouter();

// ========== 选项数据 ==========
const selects = ref<GenApi.SelectsData>({
  genTypes: [],
  formModes: [],
  formRoles: [],
  queryWheres: [],
  tableAligns: [],
  dictTypes: [],
});

// ========== 列表数据 ==========
const loading = ref(false);
const dataSource = ref<GenApi.CodesItem[]>([]);
const selectedRowKeys = ref<string[]>([]);
const pagination = reactive({
  current: 1,
  pageSize: 10,
  total: 0,
});
const searchForm = reactive<GenApi.ListParams>({
  genType: undefined,
  varName: undefined,
  genStatus: undefined,
});

const columns = [
  { dataIndex: "id", title: "ID", width: 60 },
  { dataIndex: "genType", title: "生成类型", width: 100 },
  { dataIndex: "tableName", title: "数据库表", width: 160 },
  { dataIndex: "varName", title: "实体命名", width: 140 },
  { dataIndex: "businessName", title: "生成名称", width: 140 },
  { dataIndex: "genStatus", title: "生成状态", width: 100 },
  { dataIndex: "createdAt", title: "创建时间", width: 180 },
  { fixed: "right" as const, key: "action", title: "操作", width: 160 },
];

/** 加载列表数据 */
async function loadData() {
  loading.value = true;
  try {
    const data = await getGenCodesListApi({
      page: pagination.current,
      pageSize: pagination.pageSize,
      genType: searchForm.genType,
      varName: searchForm.varName || undefined,
      genStatus: searchForm.genStatus,
    });
    dataSource.value = data.items;
    pagination.total = data.total;
  } finally {
    loading.value = false;
  }
}

function handleTableChange(pag: any) {
  pagination.current = pag.current;
  pagination.pageSize = pag.pageSize;
  loadData();
}

function handleSearch() {
  pagination.current = 1;
  loadData();
}

function handleReset() {
  searchForm.genType = undefined;
  searchForm.varName = undefined;
  searchForm.genStatus = undefined;
  pagination.current = 1;
  loadData();
}

/** 获取生成类型标签文本 */
function getGenTypeLabel(value: number): string {
  const item = selects.value.genTypes.find((t) => t.value === value);
  return item?.label || String(value);
}

/** 删除单条 */
function handleDelete(record: GenApi.CodesItem) {
  Modal.confirm({
    content: `确定要删除"${record.varName}"的生成配置吗？`,
    title: "确认删除",
    async onOk() {
      await deleteGenCodesApi([record.id]);
      message.success("删除成功");
      await loadData();
    },
  });
}

/** 批量删除 */
function handleBatchDelete() {
  if (selectedRowKeys.value.length === 0) {
    message.warning("请先选择要删除的记录");
    return;
  }
  Modal.confirm({
    content: `确定要删除选中的 ${selectedRowKeys.value.length} 条记录吗？`,
    title: "确认批量删除",
    async onOk() {
      await deleteGenCodesApi(selectedRowKeys.value);
      message.success("删除成功");
      selectedRowKeys.value = [];
      await loadData();
    },
  });
}

// ========== 立即生成弹窗 ==========
const createOpen = ref(false);
const createLoading = ref(false);
const dbTables = ref<GenApi.TableItem[]>([]);
const createForm = reactive({
  genType: undefined as number | undefined,
  tableName: "",
  moduleName: "",
  businessName: "",
  varName: "",
});

/** snake_case 转 PascalCase */
function snakeToPascal(s: string): string {
  return s
    .split("_")
    .map((p) => p.charAt(0).toUpperCase() + p.slice(1))
    .join("");
}

/** 推断模块名称（取表名前缀） */
function inferModuleName(tableName: string): string {
  const prefixMap: Record<string, string> = {
    sys: "system",
    gen: "dev",
  };
  const parts = tableName.split("_");
  if (parts.length > 1) {
    const prefix = parts[0]!;
    return prefixMap[prefix] || prefix;
  }
  return "";
}

/** 打开立即生成弹窗 */
async function openCreateModal() {
  createForm.genType = undefined;
  createForm.tableName = "";
  createForm.moduleName = "";
  createForm.businessName = "";
  createForm.varName = "";
  createOpen.value = true;
  try {
    dbTables.value = await getGenTableListApi();
  } catch {
    // 加载失败不阻塞弹窗
  }
}

/** 选择表后自动填充 */
function handleTableSelect(tableName: string) {
  const table = dbTables.value.find((t) => t.tableName === tableName);
  if (table) {
    createForm.moduleName = inferModuleName(tableName);
    createForm.businessName = table.tableComment;
    createForm.varName = snakeToPascal(tableName);
  }
}

/** 提交立即生成 */
async function handleCreateSubmit() {
  if (!createForm.genType) {
    message.warning("请选择生成类型");
    return;
  }
  if (!createForm.tableName) {
    message.warning("请选择数据库表");
    return;
  }
  if (!createForm.moduleName) {
    message.warning("请输入模块名称");
    return;
  }
  if (!createForm.varName) {
    message.warning("请输入实体命名");
    return;
  }
  createLoading.value = true;
  try {
    const result = await editGenCodesApi({
      genType: createForm.genType,
      tableName: createForm.tableName,
      moduleName: createForm.moduleName,
      businessName: createForm.businessName,
      varName: createForm.varName,
    });
    message.success("创建成功");
    createOpen.value = false;
    router.push(`/dev/gen/config/${result.id}`);
  } finally {
    createLoading.value = false;
  }
}

onMounted(async () => {
  try {
    selects.value = await getGenSelectsApi();
  } catch {
    // 选项加载失败不阻塞页面
  }
  loadData();
});
</script>

<template>
  <div class="p-4">
    <!-- 搜索区域 -->
    <a-card class="mb-4">
      <a-form layout="inline">
        <a-form-item label="生成类型">
          <a-select
            v-model:value="searchForm.genType"
            :options="selects.genTypes"
            allow-clear
            placeholder="请选择"
            style="width: 160px"
          />
        </a-form-item>
        <a-form-item label="实体命名">
          <a-input v-model:value="searchForm.varName" allow-clear placeholder="请输入实体命名" />
        </a-form-item>
        <a-form-item label="生成状态">
          <a-select
            v-model:value="searchForm.genStatus"
            allow-clear
            placeholder="请选择"
            style="width: 120px"
          >
            <a-select-option :value="-1">全部</a-select-option>
            <a-select-option :value="0">未生成</a-select-option>
            <a-select-option :value="1">已生成</a-select-option>
          </a-select>
        </a-form-item>
        <a-form-item>
          <a-button type="primary" @click="handleSearch">查询</a-button>
          <a-button class="ml-2" @click="handleReset">重置</a-button>
        </a-form-item>
      </a-form>
    </a-card>

    <!-- 操作按钮 + 列表 -->
    <a-card>
      <div class="mb-4 flex items-center justify-between">
        <span class="text-lg font-medium">代码生成</span>
        <a-space>
          <a-button @click="router.push('/dev/gen/visual')"> 可视化生成 </a-button>
          <a-button type="primary" @click="openCreateModal"> 立即生成 </a-button>
          <a-button danger @click="handleBatchDelete">批量删除</a-button>
        </a-space>
      </div>
      <a-table
        :columns="columns"
        :data-source="dataSource"
        :loading="loading"
        :pagination="{
          current: pagination.current,
          pageSize: pagination.pageSize,
          total: pagination.total,
          showSizeChanger: true,
          showTotal: (total: number) => `共 ${total} 条`,
        }"
        :row-selection="{
          selectedRowKeys,
          onChange: (keys: string[]) => (selectedRowKeys = keys),
        }"
        :scroll="{ x: 1100 }"
        row-key="id"
        size="middle"
        @change="handleTableChange"
      >
        <template #bodyCell="{ column, record }">
          <!-- 生成类型 -->
          <template v-if="column.dataIndex === 'genType'">
            <a-tag color="blue">{{ getGenTypeLabel(record.genType) }}</a-tag>
          </template>
          <!-- 生成状态 -->
          <template v-else-if="column.dataIndex === 'genStatus'">
            <a-tag :color="record.genStatus === 1 ? 'green' : 'default'">
              {{ record.genStatus === 1 ? "已生成" : "未生成" }}
            </a-tag>
          </template>
          <!-- 操作 -->
          <template v-else-if="column.key === 'action'">
            <a-button size="small" type="link" @click="router.push(`/dev/gen/config/${record.id}`)">
              生成配置
            </a-button>
            <a-button danger size="small" type="link" @click="handleDelete(record)">
              删除
            </a-button>
          </template>
        </template>
      </a-table>
    </a-card>

    <!-- 立即生成弹窗 -->
    <a-modal
      v-model:open="createOpen"
      :confirm-loading="createLoading"
      title="立即生成"
      @ok="handleCreateSubmit"
    >
      <a-form :label-col="{ span: 5 }">
        <a-form-item label="生成类型" required>
          <a-select
            v-model:value="createForm.genType"
            :options="selects.genTypes"
            placeholder="请选择生成类型"
          />
        </a-form-item>
        <a-form-item label="数据库表" required>
          <a-select
            v-model:value="createForm.tableName"
            placeholder="请选择数据库表"
            show-search
            @change="handleTableSelect"
          >
            <a-select-option v-for="t in dbTables" :key="t.tableName" :value="t.tableName">
              {{ t.tableName }} ({{ t.tableComment }})
            </a-select-option>
          </a-select>
        </a-form-item>
        <a-form-item label="模块名称" required>
          <a-input v-model:value="createForm.moduleName" placeholder="请输入模块名称，如 system" />
        </a-form-item>
        <a-form-item label="业务名称">
          <a-input v-model:value="createForm.businessName" placeholder="请输入业务名称" />
        </a-form-item>
        <a-form-item label="实体命名" required>
          <a-input v-model:value="createForm.varName" placeholder="请输入实体命名，如 SysUser" />
        </a-form-item>
      </a-form>
    </a-modal>
  </div>
</template>

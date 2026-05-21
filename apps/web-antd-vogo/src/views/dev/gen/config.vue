<script lang="ts" setup>
import { computed, onMounted, ref } from "vue";
import { useRoute, useRouter } from "vue-router";

import { IconPicker } from "@vben/common-ui";

import { message, Modal, type TreeSelectProps } from "ant-design-vue";

import {
  editGenCodesApi,
  executeGenCodeApi,
  type GenApi,
  getGenDetailApi,
  getGenSelectsApi,
  previewGenCodeApi,
  syncGenColumnsApi,
} from "#/api/dev/gen";
import { getMenuListApi, type MenuApi } from "#/api/system/menu";

defineOptions({ name: "GenConfig" });

const route = useRoute();
const router = useRouter();
const loading = ref(false);
const activeTab = ref("basic");
const menuTree = ref<TreeSelectProps["treeData"]>([]);

// 表单数据
const formData = ref<GenApi.CodesDetail>({
  id: "",
  genType: 0,
  genTemplate: 0,
  varName: "",
  options: {
    tree: { titleColumn: "", styleType: 1 },
    headOps: [],
    columnOps: [],
    autoOps: [],
    menu: { pid: "0", icon: "", name: "", sort: 0 },
    presetStep: { formGridCols: 2 },
  },
  dbName: "",
  tableName: "",
  tableComment: "",
  moduleName: "",
  businessName: "",
  schemaName: "",
  masterColumns: [],
  genStatus: 0,
  createdAt: "",
});

// 选项数据
const selects = ref<GenApi.SelectsData>({
  genTypes: [],
  formModes: [],
  formRoles: [],
  queryWheres: [],
  tableAligns: [],
  dictTypes: [],
});

// 字典选项（不需要"不绑定"项，用 allowClear 清空即可）
const dictTypeOptions = computed(() => selects.value.dictTypes);

// 主表字段名称选项（用于树表配置的树名称字段）
const columnNameOptions = computed(() =>
  formData.value.masterColumns.map((col) => ({
    value: col.name,
    label: `${col.name} (${col.dc || col.name})`,
  })),
);

// 预览
const previewOpen = ref(false);
const previewFiles = ref<GenApi.PreviewFile[]>([]);
const previewActiveKey = ref("");

// 主表字段列定义
const masterColumns = [
  { dataIndex: "name", title: "字段列名", width: 120, fixed: "left" as const },
  { dataIndex: "dc", title: "字段描述", width: 100 },
  { dataIndex: "isEdit", title: "编辑", width: 50 },
  { dataIndex: "required", title: "必填", width: 50 },
  { dataIndex: "unique", title: "唯一", width: 50 },
  { dataIndex: "formMode", title: "表单组件", width: 140 },
  { dataIndex: "dictType", title: "绑定字典", width: 120 },
  { dataIndex: "formRole", title: "验证规则", width: 100 },
  { dataIndex: "formGridSpan", key: "formGridSpan", width: 100 },
  { dataIndex: "isList", title: "列表", width: 50 },
  { dataIndex: "isExport", title: "导出", width: 50 },
  { dataIndex: "isSort", title: "排序", width: 50 },
  { dataIndex: "isQuery", title: "查询", width: 50 },
  { dataIndex: "queryWhere", title: "查询条件", width: 120 },
  { dataIndex: "align", title: "排列方式", width: 80 },
  { dataIndex: "width", title: "列宽", width: 80 },
];

// 表格头部按钮选项
const headOpsOptions = [
  { label: "新增表单按钮", value: "add" },
  { label: "批量删除按钮", value: "batchDel" },
  { label: "导出按钮", value: "export" },
];

// 表格列操作选项
const columnOpsOptions = [
  { label: "编辑", value: "edit" },
  { label: "状态修改", value: "status" },
  { label: "删除", value: "del" },
  { label: "详情页", value: "detail" },
  { label: "开启勾选列", value: "check" },
  { label: "不过滤权限", value: "skipAuth" },
];

// 高级设置选项
const autoOpsOptions = [
  { label: "生成菜单权限", value: "genMenuPermissions" },
  { label: "生成前运行 gf gen dao", value: "runDao" },
  { label: "生成后运行 gf gen service", value: "runService" },
  { label: "生成字典选项", value: "genFuncDict" },
  { label: "强制覆盖", value: "forcedCover" },
];

// 栅格列数选项
const gridColsOptions = [
  { value: 1, label: "一行一列" },
  { value: 2, label: "一行两列" },
  { value: 3, label: "一行三列" },
  { value: 4, label: "一行四列" },
];

// 字段栅格选项（动态，根据全局列数生成）
const formGridSpanOptions = computed(() => {
  const cols = formData.value.options?.presetStep?.formGridCols || 2;
  const labels = ["占一列位置", "占两列位置", "占三列位置", "占四列位置"];
  return Array.from({ length: cols }, (_, i) => ({
    value: i + 1,
    label: labels[i] || `占${i + 1}列位置`,
  }));
});

/** 构建菜单下拉树 */
function buildMenuTreeData(list: MenuApi.Item[]): TreeSelectProps["treeData"] {
  return list.map((item) => ({
    children: item.children ? buildMenuTreeData(item.children) : [],
    title: item.title || item.name,
    value: item.id,
  }));
}

function findFirstMenuId(list: MenuApi.Item[]) {
  return list[0]?.id;
}

function handleParentMenuChange(value?: string) {
  formData.value.options.menu!.pid = value ?? "0";
}

/** 加载数据 */
async function loadData() {
  const id = String(route.params.id);
  if (!id || id === "undefined") return;
  loading.value = true;
  try {
    const [detail, selectsData, menus] = await Promise.all([
      getGenDetailApi(id),
      getGenSelectsApi(),
      getMenuListApi(),
    ]);
    // 确保 options 有默认结构
    if (!detail.options) {
      detail.options = {};
    }
    if (!detail.options.tree) {
      detail.options.tree = { titleColumn: "", styleType: 1 };
    }
    if (!detail.options.headOps) {
      detail.options.headOps = [];
    }
    if (!detail.options.columnOps) {
      detail.options.columnOps = [];
    }
    if (!detail.options.autoOps) {
      detail.options.autoOps = [];
    }
    if (!detail.options.menu) {
      detail.options.menu = { pid: "0", icon: "", name: "", sort: 0 };
    }
    if (!detail.options.presetStep) {
      detail.options.presetStep = { formGridCols: 1 };
    }
    formData.value = detail;
    selects.value = selectsData;
    menuTree.value = buildMenuTreeData(menus);
    const firstMenuId = findFirstMenuId(menus);
    if (!formData.value.options.menu!.pid && firstMenuId !== undefined) {
      formData.value.options.menu!.pid = firstMenuId;
    }
  } finally {
    loading.value = false;
  }
}

/** 保存配置 */
async function handleSave() {
  loading.value = true;
  try {
    await editGenCodesApi({
      id: formData.value.id,
      genType: formData.value.genType,
      genTemplate: formData.value.genTemplate,
      varName: formData.value.varName,
      dbName: formData.value.dbName,
      tableName: formData.value.tableName,
      tableComment: formData.value.tableComment,
      moduleName: formData.value.moduleName,
      businessName: formData.value.businessName,
      schemaName: formData.value.schemaName,
      options: JSON.stringify(formData.value.options),
      masterColumns: JSON.stringify(formData.value.masterColumns),
    });
    message.success("保存成功");
  } finally {
    loading.value = false;
  }
}

/** 预览代码 */
async function handlePreview() {
  await handleSave();
  const data = await previewGenCodeApi(formData.value.id);
  previewFiles.value = data.files;
  previewActiveKey.value = data.files[0]?.name || "";
  previewOpen.value = true;
}

/** 提交生成 */
function handleExecute() {
  Modal.confirm({
    title: "确认生成",
    content: "确定要生成代码吗？",
    async onOk() {
      await handleSave();
      const data = await executeGenCodeApi(formData.value.id);
      Modal.success({
        title: "生成成功",
        content: `已生成 ${data.files.length} 个文件`,
        width: 520,
      });
      await loadData();
    },
  });
}

/** 同步/重置字段 */
function handleSync(reset: boolean) {
  if (reset) {
    Modal.confirm({
      title: "确认重置",
      content: "重置将丢失所有自定义配置，确定吗？",
      async onOk() {
        await syncGenColumnsApi(formData.value.id, true);
        await loadData();
        message.success("重置成功");
      },
    });
  } else {
    syncGenColumnsApi(formData.value.id, false).then(async () => {
      await loadData();
      message.success("同步成功");
    });
  }
}

onMounted(loadData);
</script>

<template>
  <div class="p-4">
    <!-- 顶部操作栏 -->
    <a-card class="mb-4">
      <div class="flex items-center justify-between">
        <a-button @click="router.push('/dev/gen')">返回列表</a-button>
        <a-space>
          <a-button @click="handlePreview">预览代码</a-button>
          <a-button type="primary" @click="handleExecute">提交生成</a-button>
          <a-button @click="handleSave">仅保存配置</a-button>
        </a-space>
      </div>
    </a-card>

    <!-- Tabs -->
    <a-card>
      <a-spin :spinning="loading">
        <a-tabs v-model:active-key="activeTab">
          <!-- 基本信息 -->
          <a-tab-pane key="basic" tab="基本信息">
            <a-form label-align="left" :label-col="{ flex: '92px' }" :wrapper-col="{ flex: '1' }">
              <!-- 基本设置 -->
              <a-divider orientation="left">基本设置</a-divider>
              <a-row :gutter="16">
                <a-col :span="6">
                  <a-form-item label="生成类型">
                    <a-select v-model:value="formData.genType" :options="selects.genTypes" />
                  </a-form-item>
                </a-col>
                <a-col :span="6">
                  <a-form-item label="实体命名">
                    <a-input v-model:value="formData.varName" />
                  </a-form-item>
                </a-col>
                <a-col :span="6">
                  <a-form-item label="数据库">
                    <a-input :value="formData.dbName" disabled />
                  </a-form-item>
                </a-col>
                <a-col :span="6">
                  <a-form-item label="数据库表">
                    <a-input :value="`${formData.tableName} (${formData.tableComment})`" disabled />
                  </a-form-item>
                </a-col>
              </a-row>

              <!-- 树表配置（仅树表类型显示） -->
              <template v-if="formData.genType === 11">
                <a-divider orientation="left">树表配置</a-divider>
                <a-row :gutter="16">
                  <a-col :span="6">
                    <a-form-item label="树名称字段">
                      <a-select
                        v-model:value="formData.options.tree!.titleColumn"
                        :options="columnNameOptions"
                        placeholder="请选择"
                      />
                    </a-form-item>
                  </a-col>
                  <a-col :span="6">
                    <a-form-item label="树表格样式">
                      <a-radio-group v-model:value="formData.options.tree!.styleType">
                        <a-radio :value="1">普通树表格</a-radio>
                        <a-radio :value="2">选项式树表</a-radio>
                      </a-radio-group>
                    </a-form-item>
                  </a-col>
                </a-row>
              </template>

              <!-- 表格头部按钮组 -->
              <a-divider orientation="left">表格头部按钮组</a-divider>
              <a-checkbox-group
                v-model:value="formData.options.headOps"
                :options="headOpsOptions"
              />

              <!-- 表格列操作 -->
              <a-divider orientation="left">表格列操作</a-divider>
              <a-checkbox-group
                v-model:value="formData.options.columnOps"
                :options="columnOpsOptions"
              />

              <!-- 高级设置 -->
              <a-divider orientation="left">高级设置</a-divider>
              <a-checkbox-group
                v-model:value="formData.options.autoOps"
                :options="autoOpsOptions"
              />

              <!-- 菜单配置 -->
              <a-divider orientation="left">菜单配置</a-divider>
              <a-row :gutter="16">
                <a-col :span="6">
                  <a-form-item label="上级菜单">
                    <a-tree-select
                      v-model:value="formData.options.menu!.pid"
                      :tree-data="menuTree"
                      allow-clear
                      placeholder="请选择上级菜单"
                      show-search
                      style="width: 100%"
                      tree-node-filter-prop="title"
                      @change="handleParentMenuChange"
                    />
                  </a-form-item>
                </a-col>
                <a-col :span="6">
                  <a-form-item label="菜单名称">
                    <a-input v-model:value="formData.options.menu!.name" />
                  </a-form-item>
                </a-col>
                <a-col :span="6">
                  <a-form-item label="菜单图标">
                    <IconPicker
                      v-model="formData.options.menu!.icon"
                      :page-size="48"
                      prefix="lucide"
                    />
                  </a-form-item>
                </a-col>
                <a-col :span="6">
                  <a-form-item label="菜单排序">
                    <a-input-number
                      v-model:value="formData.options.menu!.sort"
                      :min="0"
                      style="width: 100%"
                    />
                  </a-form-item>
                </a-col>
              </a-row>
            </a-form>
          </a-tab-pane>

          <!-- 主表字段 -->
          <a-tab-pane key="columns" tab="主表字段">
            <div class="mb-4">
              <a-space>
                <a-button danger @click="handleSync(true)">重置字段</a-button>
                <a-button @click="handleSync(false)">同步字段</a-button>
              </a-space>
            </div>
            <a-table
              :columns="masterColumns"
              :data-source="formData.masterColumns"
              :pagination="false"
              :scroll="{ x: 1800 }"
              row-key="id"
              size="small"
            >
              <!-- 自定义表头：栅格列 -->
              <template #headerCell="{ column }">
                <template v-if="column.key === 'formGridSpan'">
                  <div style="display: flex; gap: 4px; align-items: center">
                    <span>栅格</span>
                    <a-select
                      v-model:value="formData.options.presetStep!.formGridCols"
                      :options="gridColsOptions"
                      size="small"
                      style="width: 110px"
                      @click.stop
                    />
                  </div>
                </template>
              </template>
              <template #bodyCell="{ column, record }">
                <!-- 字段列名（只读） -->
                <template v-if="column.dataIndex === 'name'">
                  {{ record.name }}
                </template>
                <!-- 字段描述 -->
                <template v-else-if="column.dataIndex === 'dc'">
                  <a-input v-model:value="record.dc" size="small" />
                </template>
                <!-- 编辑 -->
                <template v-else-if="column.dataIndex === 'isEdit'">
                  <a-checkbox v-model:checked="record.isEdit" />
                </template>
                <!-- 必填 -->
                <template v-else-if="column.dataIndex === 'required'">
                  <a-checkbox v-model:checked="record.required" />
                </template>
                <!-- 唯一 -->
                <template v-else-if="column.dataIndex === 'unique'">
                  <a-checkbox v-model:checked="record.unique" />
                </template>
                <!-- 表单组件 -->
                <template v-else-if="column.dataIndex === 'formMode'">
                  <a-select
                    v-model:value="record.formMode"
                    :options="selects.formModes"
                    size="small"
                    style="width: 100%"
                  />
                </template>
                <!-- 绑定字典 -->
                <template v-else-if="column.dataIndex === 'dictType'">
                  <a-select
                    :value="
                      record.dictType === 0 || record.dictType === '0' ? undefined : record.dictType
                    "
                    :options="dictTypeOptions"
                    allow-clear
                    placeholder=""
                    size="small"
                    style="width: 100%"
                    @update:value="(val: any) => (record.dictType = val || '')"
                  />
                </template>
                <!-- 验证规则 -->
                <template v-else-if="column.dataIndex === 'formRole'">
                  <a-select
                    v-model:value="record.formRole"
                    :options="selects.formRoles"
                    size="small"
                    style="width: 100%"
                  />
                </template>
                <!-- 栅格 -->
                <template v-else-if="column.dataIndex === 'formGridSpan'">
                  <a-select
                    v-model:value="record.formGridSpan"
                    :options="formGridSpanOptions"
                    size="small"
                    style="width: 100%"
                  />
                </template>
                <!-- 列表 -->
                <template v-else-if="column.dataIndex === 'isList'">
                  <a-checkbox v-model:checked="record.isList" />
                </template>
                <!-- 导出 -->
                <template v-else-if="column.dataIndex === 'isExport'">
                  <a-checkbox v-model:checked="record.isExport" />
                </template>
                <!-- 排序 -->
                <template v-else-if="column.dataIndex === 'isSort'">
                  <a-checkbox v-model:checked="record.isSort" />
                </template>
                <!-- 查询 -->
                <template v-else-if="column.dataIndex === 'isQuery'">
                  <a-checkbox v-model:checked="record.isQuery" />
                </template>
                <!-- 查询条件 -->
                <template v-else-if="column.dataIndex === 'queryWhere'">
                  <a-select
                    v-model:value="record.queryWhere"
                    :options="selects.queryWheres"
                    size="small"
                    style="width: 100%"
                  />
                </template>
                <!-- 排列方式 -->
                <template v-else-if="column.dataIndex === 'align'">
                  <a-select
                    v-model:value="record.align"
                    :options="selects.tableAligns"
                    size="small"
                    style="width: 100%"
                  />
                </template>
                <!-- 列宽 -->
                <template v-else-if="column.dataIndex === 'width'">
                  <a-input-number
                    v-model:value="record.width"
                    :max="2000"
                    :min="0"
                    size="small"
                    style="width: 100%"
                  />
                </template>
              </template>
            </a-table>
          </a-tab-pane>
        </a-tabs>
      </a-spin>
    </a-card>

    <!-- 预览弹窗 -->
    <a-modal v-model:open="previewOpen" :footer="null" title="代码预览" width="900px">
      <a-tabs v-model:active-key="previewActiveKey">
        <a-tab-pane v-for="file in previewFiles" :key="file.name" :tab="file.name">
          <div class="mb-2 text-xs text-gray-500">{{ file.path }}</div>
          <pre
            class="max-h-[500px] overflow-auto rounded bg-gray-50 p-4"
          ><code>{{ file.content }}</code></pre>
        </a-tab-pane>
      </a-tabs>
    </a-modal>
  </div>
</template>

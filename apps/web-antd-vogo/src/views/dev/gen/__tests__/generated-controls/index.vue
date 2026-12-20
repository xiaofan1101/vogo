<!-- vogo:generated -->
<script lang="ts" setup>
import type { GenControlMatrixApi } from './api';

import type { ListFilterField, ListFilterValues } from '#/utils/list-filters';

import { computed, onMounted, reactive, ref } from 'vue';

import { IconifyIcon } from '@vben/icons';

import { message, Modal } from 'ant-design-vue';

import AttachmentCell from '#/components/attachment-cell.vue';
import BusinessDataView from '#/components/business-data-view.vue';
import ColorInput from '#/components/color-input.vue';
import DictSelect from '#/components/dict-select.vue';
import DictTag from '#/components/dict-tag.vue';
import FormIconPicker from '#/components/form-icon-picker.vue';
import HistoryRangePicker from '#/components/history-range-picker.vue';
import ListCreateButton from '#/components/list-create-button.vue';
import ListMoreFilters from '#/components/list-more-filters.vue';
import ListSearchActions from '#/components/list-search-actions.vue';
import ReferenceCascader from '#/components/reference-cascader.vue';
import ReferenceSelect from '#/components/reference-select.vue';
import TableBatchActions from '#/components/table-batch-actions.vue';
import TableRowActions from '#/components/table-row-actions.vue';
import { useDictOptions } from '#/composables/use-dict-options';
import { useFieldAccess } from '#/composables/use-field-access';
import { useListExport } from '#/composables/use-list-export';
import { useListQuery } from '#/composables/use-list-query';
import { useReferenceLabels } from '#/composables/use-reference-labels';
import { useTableBatchSelection } from '#/composables/use-table-batch-selection';
import { $t } from '#/locales';
import { createActionColumn } from '#/utils/action-column';
import { createAuditColumns } from '#/utils/audit-columns';
import { renderDateTimeCell } from '#/utils/date-time-cell';
import { decimalText } from '#/utils/generated-form';
import {
  buildListFilterParams,
  resetListFilters,
  setFilterCalendarRange,
  setFilterDateRange,
} from '#/utils/list-filters';

import { completeListFilterFields } from '../generated-list/complete-list-filter-fields';
import { deleteGenControlMatrixApi, getGenControlMatrixListApi } from './api';
import EditModal from './edit.vue';

// 与生成的菜单名一致：标签页缓存（keep-alive）按菜单名找页面组件。
defineOptions({ name: 'GenControlMatrixManagement' });

const loading = ref(false);
const { listExport, setListExport } = useListExport();
const dataSource = ref<GenControlMatrixApi.Item[]>([]);
const pagination = reactive({ current: 1, pageSize: 10, total: 0 });
const userIdLabels = useReferenceLabels('admin_user', () =>
  dataSource.value.map((row) => row.userId),
);
const usersLabels = useReferenceLabels('admin_user', () =>
  dataSource.value.map((row) => row.users),
);
const deptIdLabels = useReferenceLabels('admin_dept', () =>
  dataSource.value.map((row) => row.deptId),
);
const areaIdLabels = useReferenceLabels(
  'admin_dept',
  () => dataSource.value.map((row) => row.areaId),
  true,
);
const searchForm = ref<GenControlMatrixApi.ListParams>({});
// day 的区间选择器的值是界面上看到的日期，查询时换算成接口的起止参数（见 useListQuery）。
const dayRange = ref<[string, string]>();
// startedAt 的区间选择器的值是界面上看到的时间，查询时换算成接口的起止参数（见 useListQuery）。
const startedAtRange = ref<[string, string]>();
// zonedAt 的区间选择器的值是界面上看到的时间，查询时换算成接口的起止参数（见 useListQuery）。
const zonedAtRange = ref<[string, string]>();
const statesDictOptions = useDictOptions(() => 'sys_common_status');
const choicesDictOptions = useDictOptions(() => 'sys_common_status');
const booleanOptions = computed(() => [
  { label: $t('listFilter.options.boolean.true'), value: true },
  { label: $t('listFilter.options.boolean.false'), value: false },
]);
// 「更多筛选」：创建时间区间，加上后端 listfilter/catalog.json 里 gencheck:gen-control-matrix 一项的字段（ID、创建人、修改人、修改时间）。
const extraFilters = reactive<ListFilterValues>({});
const extraFilterFields = computed<ListFilterField[]>(() => [
  {
    key: 'createdFrom',
    toKey: 'createdTo',
    label: $t('listFilter.createdRange'),
    kind: 'date-range',
  },
]);
const completeFilterFields = computed(() =>
  completeListFilterFields('gencheck:gen-control-matrix', extraFilterFields.value),
);
// 回收站列表显示的列，与后端回收站资源的 Fields 一致（值按列名返回）。
const deletedFields = computed(() => [
  { key: 'name', title: $t('gencheck.generated.gen_control_matrix.fields.name') },
  { key: 'memo', title: $t('gencheck.generated.gen_control_matrix.fields.memo') },
  { key: 'body', title: $t('gencheck.generated.gen_control_matrix.fields.body') },
]);
const editOpen = ref(false);
const editRecordId = ref<null | string>(null);

const columns = computed(() => [
  {
    dataIndex: 'id',
    title: $t('gencheck.generated.gen_control_matrix.fields.id'),
    width: 200,
    fixed: 'left' as const,
    align: 'right' as const,
  },
  {
    dataIndex: 'name',
    title: $t('gencheck.generated.gen_control_matrix.fields.name'),
    width: 220,
    fixed: 'left' as const,
  },
  {
    dataIndex: 'smallValue',
    title: $t('gencheck.generated.gen_control_matrix.fields.smallValue'),
    width: 100,
    align: 'right' as const,
  },
  {
    dataIndex: 'quantity',
    title: $t('gencheck.generated.gen_control_matrix.fields.quantity'),
    width: 100,
    align: 'right' as const,
  },
  {
    dataIndex: 'bigValue',
    title: $t('gencheck.generated.gen_control_matrix.fields.bigValue'),
    width: 100,
    align: 'right' as const,
  },
  {
    dataIndex: 'price',
    title: $t('gencheck.generated.gen_control_matrix.fields.price'),
    width: 150,
    align: 'right' as const,
  },
  {
    dataIndex: 'memo',
    title: $t('gencheck.generated.gen_control_matrix.fields.memo'),
    width: 300,
  },
  {
    dataIndex: 'body',
    title: $t('gencheck.generated.gen_control_matrix.fields.body'),
    width: 300,
  },
  {
    dataIndex: 'icon',
    title: $t('gencheck.generated.gen_control_matrix.fields.icon'),
    width: 150,
  },
  {
    dataIndex: 'color',
    title: $t('gencheck.generated.gen_control_matrix.fields.color'),
    width: 150,
  },
  {
    dataIndex: 'enabled',
    title: $t('gencheck.generated.gen_control_matrix.fields.enabled'),
    width: 80,
  },
  {
    dataIndex: 'active',
    title: $t('gencheck.generated.gen_control_matrix.fields.active'),
    width: 100,
  },
  {
    dataIndex: 'rating',
    title: $t('gencheck.generated.gen_control_matrix.fields.rating'),
    width: 100,
  },
  {
    dataIndex: 'day',
    title: $t('gencheck.generated.gen_control_matrix.fields.day'),
    width: 180,
  },
  {
    dataIndex: 'startedAt',
    title: $t('gencheck.generated.gen_control_matrix.fields.startedAt'),
    width: 180,
    customRender: renderDateTimeCell,
  },
  {
    dataIndex: 'zonedAt',
    title: $t('gencheck.generated.gen_control_matrix.fields.zonedAt'),
    width: 180,
    customRender: renderDateTimeCell,
  },
  {
    dataIndex: 'state',
    title: $t('gencheck.generated.gen_control_matrix.fields.state'),
    width: 150,
  },
  {
    dataIndex: 'choice',
    title: $t('gencheck.generated.gen_control_matrix.fields.choice'),
    width: 100,
  },
  {
    dataIndex: 'states',
    title: $t('gencheck.generated.gen_control_matrix.fields.states'),
    width: 150,
  },
  {
    dataIndex: 'choices',
    title: $t('gencheck.generated.gen_control_matrix.fields.choices'),
    width: 150,
  },
  {
    dataIndex: 'userId',
    title: $t('gencheck.generated.gen_control_matrix.fields.userId'),
    width: 200,
  },
  {
    dataIndex: 'users',
    title: $t('gencheck.generated.gen_control_matrix.fields.users'),
    width: 150,
  },
  {
    dataIndex: 'deptId',
    title: $t('gencheck.generated.gen_control_matrix.fields.deptId'),
    width: 200,
  },
  {
    dataIndex: 'areaId',
    title: $t('gencheck.generated.gen_control_matrix.fields.areaId'),
    width: 200,
  },
  {
    dataIndex: 'photo',
    title: $t('gencheck.generated.gen_control_matrix.fields.photo'),
    width: 100,
  },
  {
    dataIndex: 'photos',
    title: $t('gencheck.generated.gen_control_matrix.fields.photos'),
    width: 150,
  },
  {
    dataIndex: 'fileId',
    title: $t('gencheck.generated.gen_control_matrix.fields.fileId'),
    width: 200,
  },
  {
    dataIndex: 'files',
    title: $t('gencheck.generated.gen_control_matrix.fields.files'),
    width: 150,
  },
  {
    dataIndex: 'phone',
    title: $t('gencheck.generated.gen_control_matrix.fields.phone'),
    width: 140,
  },
  {
    dataIndex: 'email',
    title: $t('gencheck.generated.gen_control_matrix.fields.email'),
    width: 240,
  },
  {
    dataIndex: 'ip',
    title: $t('gencheck.generated.gen_control_matrix.fields.ip'),
    width: 150,
  },
  {
    dataIndex: 'identityCard',
    title: $t('gencheck.generated.gen_control_matrix.fields.identityCard'),
    width: 150,
  },
  {
    dataIndex: 'digits',
    title: $t('gencheck.generated.gen_control_matrix.fields.digits'),
    width: 150,
  },
  {
    dataIndex: 'amount',
    title: $t('gencheck.generated.gen_control_matrix.fields.amount'),
    width: 150,
  },
  {
    dataIndex: 'order',
    title: $t('gencheck.generated.gen_control_matrix.fields.order'),
    width: 150,
  },
  {
    dataIndex: 'keyword',
    title: $t('gencheck.generated.gen_control_matrix.fields.keyword'),
    width: 300,
  },
  {
    dataIndex: 'smallSwitch',
    title: $t('gencheck.generated.gen_control_matrix.fields.smallSwitch'),
    width: 100,
  },
  {
    dataIndex: 'version',
    title: $t('gencheck.generated.gen_control_matrix.fields.version'),
    width: 100,
  },
  {
    dataIndex: 'smallState',
    title: $t('gencheck.generated.gen_control_matrix.fields.smallState'),
    width: 100,
  },
  {
    dataIndex: 'intState',
    title: $t('gencheck.generated.gen_control_matrix.fields.intState'),
    width: 100,
  },
  {
    dataIndex: 'textChoice',
    title: $t('gencheck.generated.gen_control_matrix.fields.textChoice'),
    width: 150,
  },
  {
    dataIndex: 'smallChoice',
    title: $t('gencheck.generated.gen_control_matrix.fields.smallChoice'),
    width: 100,
  },
  ...createAuditColumns(),
  createActionColumn(2),
]);
const {
  clearSelection: clearBatchSelection,
  handleBatchDelete,
  loadingAction: batchLoadingAction,
  rowSelection: batchRowSelection,
  selectedRowKeys: batchSelectedRowKeys,
} = useTableBatchSelection<GenControlMatrixApi.Item>({
  deleteRequest: deleteGenControlMatrixApi,
  onSuccess: loadData,
});

const {
  applied,
  sorting,
  refresh,
  search: handleSearch,
} = useListQuery({
  clearSelection: clearBatchSelection,
  filters: () => {
    // 时间区间按界面时区转成 RFC 3339，日期区间是 YYYY-MM-DD；终点都不包含（时间加一秒、日期加一天）。
    const ranges: ListFilterValues = {};
    setFilterCalendarRange(ranges, 'dayFrom', 'dayTo', dayRange.value);
    setFilterDateRange(ranges, 'startedAtFrom', 'startedAtTo', startedAtRange.value);
    setFilterDateRange(ranges, 'zonedAtFrom', 'zonedAtTo', zonedAtRange.value);
    return {
      ...searchForm.value,
      ...ranges,
      ...buildListFilterParams(extraFilters),
    };
  },
  load: loadData,
  pagination,
});

async function loadData() {
  const request = sorting.start();
  loading.value = true;
  try {
    const params = {
      ...applied.value,
      ...sorting.params,
      page: pagination.current,
      pageSize: pagination.pageSize,
    };
    const res = await getGenControlMatrixListApi(params);
    if (!request.accept()) return;
    dataSource.value = res.items;
    pagination.total = res.total;
    setListExport('gen_gen_control_matrix', params, res);
  } finally {
    if (request.finish()) loading.value = false;
  }
}

function handleTableChange(pag: { current?: number; pageSize?: number }) {
  pagination.current = pag.current ?? 1;
  pagination.pageSize = pag.pageSize ?? pagination.pageSize;
  loadData();
}

function handleDataViewChange() {
  sorting.reset(true);
  pagination.current = 1;
  void refresh();
}

function handleReset() {
  sorting.reset();
  searchForm.value = {};
  dayRange.value = undefined;
  startedAtRange.value = undefined;
  zonedAtRange.value = undefined;
  resetListFilters(extraFilters);
  handleSearch();
}

function handleAdd() {
  editRecordId.value = null;
  editOpen.value = true;
}

// 编辑弹窗按 id 取完整数据，不用列表行：列表行只有进列表的字段。
function handleEdit(record: GenControlMatrixApi.Item) {
  editRecordId.value = record.id;
  editOpen.value = true;
}

function handleDelete(record: GenControlMatrixApi.Item) {
  Modal.confirm({
    title: $t('ui.actionMessage.deleteConfirm', [
      $t('gencheck.generated.gen_control_matrix.title'),
    ]),
    async onOk() {
      await deleteGenControlMatrixApi([record.id]);
      // 删掉的行不能留在勾选里，否则之后的批量操作会整批失败。
      clearBatchSelection();
      message.success(
        $t('ui.actionMessage.deleteSuccess', [$t('gencheck.generated.gen_control_matrix.title')]),
      );
      await loadData();
    },
  });
}

onMounted(loadData);

// 字段权限：搜索项、表格列和编辑弹窗按角色对这个资源的字段设置隐藏或只读。
useFieldAccess('gencheck:gen-control-matrix');
</script>

<template>
  <BusinessDataView
    :title="$t('gencheck.generated.gen_control_matrix.title')"
    resource="gencheck:gen-control-matrix"
    :fields="deletedFields"
    :list-export="listExport"
    @change="handleDataViewChange"
    @restored="loadData"
  >
    <template #search>
      <a-form layout="inline" @submit.prevent="handleSearch">
        <a-form-item
          :label="$t('gencheck.generated.gen_control_matrix.fields.name')"
          data-field="name"
          data-field-query
        >
          <a-input
            v-model:value="searchForm.name"
            allow-clear
            :placeholder="
              $t('ui.formRules.required', [$t('gencheck.generated.gen_control_matrix.fields.name')])
            "
          />
        </a-form-item>
        <a-form-item
          :label="$t('gencheck.generated.gen_control_matrix.fields.smallValue')"
          data-field="smallValue"
          data-field-query
        >
          <a-input-number
            v-model:value="searchForm.smallValue"
            :placeholder="
              $t('ui.formRules.required', [
                $t('gencheck.generated.gen_control_matrix.fields.smallValue'),
              ])
            "
          />
        </a-form-item>
        <a-form-item
          :label="$t('gencheck.generated.gen_control_matrix.fields.quantity')"
          data-field="quantity"
          data-field-query
        >
          <a-input-number
            v-model:value="searchForm.quantity"
            :placeholder="
              $t('ui.formRules.required', [
                $t('gencheck.generated.gen_control_matrix.fields.quantity'),
              ])
            "
          />
        </a-form-item>
        <a-form-item
          :label="$t('gencheck.generated.gen_control_matrix.fields.bigValue')"
          data-field="bigValue"
          data-field-query
        >
          <a-input-number
            v-model:value="searchForm.bigValue"
            string-mode
            :placeholder="
              $t('ui.formRules.required', [
                $t('gencheck.generated.gen_control_matrix.fields.bigValue'),
              ])
            "
          />
        </a-form-item>
        <a-form-item
          :label="$t('gencheck.generated.gen_control_matrix.fields.price')"
          data-field="price"
          data-field-query
        >
          <a-input-number
            v-model:value="searchForm.priceFrom"
            :placeholder="$t('listFilter.minimum')"
            string-mode
          />
          <span class="mx-1">–</span>
          <a-input-number
            v-model:value="searchForm.priceTo"
            :placeholder="$t('listFilter.maximum')"
            string-mode
          />
        </a-form-item>
        <a-form-item
          :label="$t('gencheck.generated.gen_control_matrix.fields.memo')"
          data-field="memo"
          data-field-query
        >
          <a-input
            v-model:value="searchForm.memo"
            allow-clear
            :placeholder="
              $t('ui.formRules.required', [$t('gencheck.generated.gen_control_matrix.fields.memo')])
            "
          />
        </a-form-item>
        <a-form-item
          :label="$t('gencheck.generated.gen_control_matrix.fields.icon')"
          data-field="icon"
          data-field-query
        >
          <FormIconPicker v-model="searchForm.icon" />
        </a-form-item>
        <a-form-item
          :label="$t('gencheck.generated.gen_control_matrix.fields.color')"
          data-field="color"
          data-field-query
        >
          <ColorInput v-model:value="searchForm.color" />
        </a-form-item>
        <a-form-item
          :label="$t('gencheck.generated.gen_control_matrix.fields.enabled')"
          data-field="enabled"
          data-field-query
        >
          <a-select
            v-model:value="searchForm.enabled"
            allow-clear
            :options="booleanOptions"
            :placeholder="$t('listFilter.all')"
            style="width: 120px"
          />
        </a-form-item>
        <a-form-item
          :label="$t('gencheck.generated.gen_control_matrix.fields.active')"
          data-field="active"
          data-field-query
        >
          <a-select
            v-model:value="searchForm.active"
            allow-clear
            :options="[
              { label: $t('common.enabled'), value: 1 },
              { label: $t('common.disabled'), value: 0 },
            ]"
            :placeholder="$t('listFilter.all')"
            style="width: 120px"
          />
        </a-form-item>
        <a-form-item
          :label="$t('gencheck.generated.gen_control_matrix.fields.rating')"
          data-field="rating"
          data-field-query
        >
          <a-input-number
            v-model:value="searchForm.rating"
            :placeholder="
              $t('ui.formRules.required', [
                $t('gencheck.generated.gen_control_matrix.fields.rating'),
              ])
            "
          />
        </a-form-item>
        <a-form-item
          :label="$t('gencheck.generated.gen_control_matrix.fields.day')"
          data-field="day"
          data-field-query
        >
          <HistoryRangePicker
            v-model:value="dayRange"
            :show-time="false"
            value-format="YYYY-MM-DD"
          />
        </a-form-item>
        <a-form-item
          :label="$t('gencheck.generated.gen_control_matrix.fields.startedAt')"
          data-field="startedAt"
          data-field-query
        >
          <HistoryRangePicker v-model:value="startedAtRange" />
        </a-form-item>
        <a-form-item
          :label="$t('gencheck.generated.gen_control_matrix.fields.zonedAt')"
          data-field="zonedAt"
          data-field-query
        >
          <HistoryRangePicker v-model:value="zonedAtRange" />
        </a-form-item>
        <a-form-item
          :label="$t('gencheck.generated.gen_control_matrix.fields.state')"
          data-field="state"
          data-field-query
        >
          <DictSelect
            v-model:value="searchForm.state"
            allow-clear
            type="sys_common_status"
            :placeholder="$t('listFilter.all')"
            style="width: 150px"
          />
        </a-form-item>
        <a-form-item
          :label="$t('gencheck.generated.gen_control_matrix.fields.choice')"
          data-field="choice"
          data-field-query
        >
          <DictSelect
            v-model:value="searchForm.choice"
            allow-clear
            type="sys_common_status"
            value-type="number"
            :placeholder="$t('listFilter.all')"
            style="width: 150px"
          />
        </a-form-item>
        <a-form-item
          :label="$t('gencheck.generated.gen_control_matrix.fields.states')"
          data-field="states"
          data-field-query
        >
          <a-select
            v-model:value="searchForm.states"
            mode="multiple"
            allow-clear
            :max-tag-count="2"
            :options="statesDictOptions.map((item) => ({ label: item.label, value: item.value }))"
            :placeholder="$t('listFilter.all')"
            style="min-width: 180px"
          />
        </a-form-item>
        <a-form-item
          :label="$t('gencheck.generated.gen_control_matrix.fields.choices')"
          data-field="choices"
          data-field-query
        >
          <a-select
            v-model:value="searchForm.choices"
            mode="multiple"
            allow-clear
            :max-tag-count="2"
            :options="choicesDictOptions.map((item) => ({ label: item.label, value: item.value }))"
            :placeholder="$t('listFilter.all')"
            style="min-width: 180px"
          />
        </a-form-item>
        <a-form-item
          :label="$t('gencheck.generated.gen_control_matrix.fields.userId')"
          data-field="userId"
          data-field-query
        >
          <ReferenceSelect
            v-model:value="searchForm.userId"
            table="admin_user"
            :placeholder="$t('listFilter.all')"
            style="min-width: 180px"
          />
        </a-form-item>
        <a-form-item
          :label="$t('gencheck.generated.gen_control_matrix.fields.users')"
          data-field="users"
          data-field-query
        >
          <ReferenceSelect
            v-model:value="searchForm.users"
            table="admin_user"
            mode="multiple"
            :placeholder="$t('listFilter.all')"
            style="min-width: 180px"
          />
        </a-form-item>
        <a-form-item
          :label="$t('gencheck.generated.gen_control_matrix.fields.deptId')"
          data-field="deptId"
          data-field-query
        >
          <ReferenceSelect
            v-model:value="searchForm.deptId"
            table="admin_dept"
            tree
            :placeholder="$t('listFilter.all')"
            style="min-width: 180px"
          />
        </a-form-item>
        <a-form-item
          :label="$t('gencheck.generated.gen_control_matrix.fields.areaId')"
          data-field="areaId"
          data-field-query
        >
          <ReferenceCascader
            v-model:value="searchForm.areaId"
            table="admin_dept"
            :placeholder="$t('listFilter.all')"
            style="min-width: 180px"
          />
        </a-form-item>
        <a-form-item
          :label="$t('gencheck.generated.gen_control_matrix.fields.phone')"
          data-field="phone"
          data-field-query
        >
          <a-input
            v-model:value="searchForm.phone"
            allow-clear
            :placeholder="
              $t('ui.formRules.required', [
                $t('gencheck.generated.gen_control_matrix.fields.phone'),
              ])
            "
          />
        </a-form-item>
        <a-form-item
          :label="$t('gencheck.generated.gen_control_matrix.fields.email')"
          data-field="email"
          data-field-query
        >
          <a-input
            v-model:value="searchForm.email"
            allow-clear
            :placeholder="
              $t('ui.formRules.required', [
                $t('gencheck.generated.gen_control_matrix.fields.email'),
              ])
            "
          />
        </a-form-item>
        <a-form-item
          :label="$t('gencheck.generated.gen_control_matrix.fields.ip')"
          data-field="ip"
          data-field-query
        >
          <a-input
            v-model:value="searchForm.ip"
            allow-clear
            :placeholder="
              $t('ui.formRules.required', [$t('gencheck.generated.gen_control_matrix.fields.ip')])
            "
          />
        </a-form-item>
        <a-form-item
          :label="$t('gencheck.generated.gen_control_matrix.fields.identityCard')"
          data-field="identityCard"
          data-field-query
        >
          <a-input
            v-model:value="searchForm.identityCard"
            allow-clear
            :placeholder="
              $t('ui.formRules.required', [
                $t('gencheck.generated.gen_control_matrix.fields.identityCard'),
              ])
            "
          />
        </a-form-item>
        <a-form-item
          :label="$t('gencheck.generated.gen_control_matrix.fields.digits')"
          data-field="digits"
          data-field-query
        >
          <a-input
            v-model:value="searchForm.digits"
            allow-clear
            :placeholder="
              $t('ui.formRules.required', [
                $t('gencheck.generated.gen_control_matrix.fields.digits'),
              ])
            "
          />
        </a-form-item>
        <a-form-item
          :label="$t('gencheck.generated.gen_control_matrix.fields.amount')"
          data-field="amount"
          data-field-query
        >
          <a-input
            v-model:value="searchForm.amount"
            allow-clear
            :placeholder="
              $t('ui.formRules.required', [
                $t('gencheck.generated.gen_control_matrix.fields.amount'),
              ])
            "
          />
        </a-form-item>
        <a-form-item
          :label="$t('gencheck.generated.gen_control_matrix.fields.order')"
          data-field="order"
          data-field-query
        >
          <a-input
            v-model:value="searchForm.order"
            allow-clear
            :placeholder="
              $t('ui.formRules.required', [
                $t('gencheck.generated.gen_control_matrix.fields.order'),
              ])
            "
          />
        </a-form-item>
        <a-form-item
          :label="$t('gencheck.generated.gen_control_matrix.fields.keyword')"
          data-field="keyword"
          data-field-query
        >
          <a-input
            v-model:value="searchForm.keyword"
            allow-clear
            :placeholder="
              $t('ui.formRules.required', [
                $t('gencheck.generated.gen_control_matrix.fields.keyword'),
              ])
            "
          />
        </a-form-item>
        <a-form-item
          :label="$t('gencheck.generated.gen_control_matrix.fields.smallSwitch')"
          data-field="smallSwitch"
          data-field-query
        >
          <a-select
            v-model:value="searchForm.smallSwitch"
            allow-clear
            :options="[
              { label: $t('common.enabled'), value: 1 },
              { label: $t('common.disabled'), value: 0 },
            ]"
            :placeholder="$t('listFilter.all')"
            style="width: 120px"
          />
        </a-form-item>
        <a-form-item
          :label="$t('gencheck.generated.gen_control_matrix.fields.version')"
          data-field="version"
          data-field-query
        >
          <a-input-number
            v-model:value="searchForm.version"
            :placeholder="
              $t('ui.formRules.required', [
                $t('gencheck.generated.gen_control_matrix.fields.version'),
              ])
            "
          />
        </a-form-item>
        <a-form-item
          :label="$t('gencheck.generated.gen_control_matrix.fields.smallState')"
          data-field="smallState"
          data-field-query
        >
          <DictSelect
            v-model:value="searchForm.smallState"
            allow-clear
            type="sys_common_status"
            value-type="number"
            :placeholder="$t('listFilter.all')"
            style="width: 150px"
          />
        </a-form-item>
        <a-form-item
          :label="$t('gencheck.generated.gen_control_matrix.fields.intState')"
          data-field="intState"
          data-field-query
        >
          <DictSelect
            v-model:value="searchForm.intState"
            allow-clear
            type="sys_common_status"
            value-type="number"
            :placeholder="$t('listFilter.all')"
            style="width: 150px"
          />
        </a-form-item>
        <a-form-item
          :label="$t('gencheck.generated.gen_control_matrix.fields.textChoice')"
          data-field="textChoice"
          data-field-query
        >
          <DictSelect
            v-model:value="searchForm.textChoice"
            allow-clear
            type="sys_common_status"
            :placeholder="$t('listFilter.all')"
            style="width: 150px"
          />
        </a-form-item>
        <a-form-item
          :label="$t('gencheck.generated.gen_control_matrix.fields.smallChoice')"
          data-field="smallChoice"
          data-field-query
        >
          <DictSelect
            v-model:value="searchForm.smallChoice"
            allow-clear
            type="sys_common_status"
            value-type="number"
            :placeholder="$t('listFilter.all')"
            style="width: 150px"
          />
        </a-form-item>
        <a-form-item>
          <ListMoreFilters
            :model-value="extraFilters"
            :fields="completeFilterFields"
            @search="handleSearch"
          />
        </a-form-item>
        <a-form-item>
          <ListSearchActions :loading="loading" @reset="handleReset" @refresh="refresh" />
        </a-form-item>
      </a-form>
    </template>
    <template #extra>
      <ListCreateButton v-access:code="'gencheck:gen-control-matrix:add'" @click="handleAdd">{{
        $t('common.create')
      }}</ListCreateButton>
    </template>
    <template #batch>
      <TableBatchActions
        allow-delete
        delete-access-code="gencheck:gen-control-matrix:delete"
        :loading-action="batchLoadingAction"
        :selected-count="batchSelectedRowKeys.length"
        @clear="clearBatchSelection"
        @delete="handleBatchDelete"
      />
    </template>
    <a-table
      :sorting="sorting"
      sort-resource="gencheck:gen-control-matrix"
      :scroll="{ x: 'max-content' }"
      :columns="columns"
      :data-source="dataSource"
      :loading="loading"
      :pagination="{ ...pagination, showSizeChanger: true }"
      :row-selection="batchRowSelection"
      row-key="id"
      size="middle"
      @change="handleTableChange"
    >
      <template #bodyCell="{ column, record }">
        <span v-if="column.dataIndex === 'price'" v-text="decimalText(record.price, 4)"></span>
        <IconifyIcon
          v-if="column.dataIndex === 'icon' && record.icon"
          :icon="record.icon"
          class="size-5"
        />
        <span
          v-if="column.dataIndex === 'color' && record.color"
          class="inline-flex items-center gap-2"
          dir="ltr"
        >
          <span class="size-4 rounded border" :style="{ backgroundColor: record.color }"></span>
          <span v-text="record.color"></span>
        </span>
        <a-switch v-if="column.dataIndex === 'enabled'" :checked="record.enabled" disabled />
        <a-switch
          v-if="column.dataIndex === 'active'"
          :checked="record.active"
          :checked-value="1"
          :un-checked-value="0"
          disabled
        />
        <a-rate v-if="column.dataIndex === 'rating'" :value="record.rating" :count="7" disabled />
        <template v-if="column.dataIndex === 'state'">
          <DictTag type="sys_common_status" :value="record.state" />
        </template>
        <template v-if="column.dataIndex === 'choice'">
          <DictTag type="sys_common_status" :value="record.choice" />
        </template>
        <template v-if="column.dataIndex === 'states'">
          <DictTag
            v-for="value in record.states"
            :key="value"
            type="sys_common_status"
            :value="value"
          />
        </template>
        <template v-if="column.dataIndex === 'choices'">
          <DictTag
            v-for="value in record.choices"
            :key="value"
            type="sys_common_status"
            :value="value"
          />
        </template>
        <span v-if="column.dataIndex === 'userId'" v-text="userIdLabels(record.userId)"></span>
        <span v-if="column.dataIndex === 'users'" v-text="usersLabels(record.users)"></span>
        <span v-if="column.dataIndex === 'deptId'" v-text="deptIdLabels(record.deptId)"></span>
        <span v-if="column.dataIndex === 'areaId'" v-text="areaIdLabels(record.areaId)"></span>
        <AttachmentCell
          v-if="column.dataIndex === 'photo'"
          kind="image"
          :name="record.photoName || ''"
          :url="record.photoUrl"
        />
        <AttachmentCell
          v-if="column.dataIndex === 'photos'"
          kind="image"
          :name="record.photosName || ''"
          :url="record.photosUrl"
          :count="record.photos?.length"
        />
        <AttachmentCell
          v-if="column.dataIndex === 'fileId'"
          kind="file"
          :name="record.fileIdName || ''"
          :url="record.fileIdUrl"
        />
        <AttachmentCell
          v-if="column.dataIndex === 'files'"
          kind="file"
          :name="record.filesName || ''"
          :url="record.filesUrl"
          :count="record.files?.length"
        />
        <a-switch
          v-if="column.dataIndex === 'smallSwitch'"
          :checked="record.smallSwitch"
          :checked-value="1"
          :un-checked-value="0"
          disabled
        />
        <a-rate v-if="column.dataIndex === 'version'" :value="record.version" :count="5" disabled />
        <template v-if="column.dataIndex === 'smallState'">
          <DictTag type="sys_common_status" :value="record.smallState" />
        </template>
        <template v-if="column.dataIndex === 'intState'">
          <DictTag type="sys_common_status" :value="record.intState" />
        </template>
        <template v-if="column.dataIndex === 'textChoice'">
          <DictTag type="sys_common_status" :value="record.textChoice" />
        </template>
        <template v-if="column.dataIndex === 'smallChoice'">
          <DictTag type="sys_common_status" :value="record.smallChoice" />
        </template>
        <TableRowActions
          v-if="column.key === 'action'"
          :items="[
            {
              key: 'edit',
              access: 'gencheck:gen-control-matrix:edit',
              label: $t('common.edit'),
              run: () => handleEdit(record),
            },
            {
              key: 'delete',
              access: 'gencheck:gen-control-matrix:delete',
              label: $t('common.delete'),
              danger: true,
              run: () => handleDelete(record),
            },
          ]"
        />
      </template>
    </a-table>
    <EditModal v-model:open="editOpen" :record-id="editRecordId" @success="loadData" />
  </BusinessDataView>
</template>

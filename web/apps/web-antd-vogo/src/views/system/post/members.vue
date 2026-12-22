<script lang="ts" setup>
import type { PostApi } from '#/api/system/post';
import type { UserApi } from '#/api/system/user';

import { computed, reactive, ref, watch } from 'vue';

import { getUserListApi } from '#/api/system/user';
import DictTag from '#/components/dict-tag.vue';
import TableExportScope from '#/components/table-export-scope.vue';
import { useListQuery } from '#/composables/use-list-query';
import { useTableExportSelection } from '#/composables/use-table-batch-selection';
import { $t } from '#/locales';
import { LIST_WIDTH } from '#/utils/list-column-width';

defineOptions({ name: 'PostMembers' });

const props = defineProps<{
  post?: Pick<PostApi.Item, 'id' | 'name'>;
}>();

const open = defineModel<boolean>('open', { default: false });

const PAGE_SIZE = 10;
const loading = ref(false);
const members = ref<UserApi.Item[]>([]);
const exportSelection = useTableExportSelection(() => members.value.map((row) => row.id));
const keyword = ref('');
const pagination = reactive({ current: 1, pageSize: PAGE_SIZE, total: 0 });

const columns = computed(() => [
  { dataIndex: 'username', title: $t('system.texts.username'), width: LIST_WIDTH.username },
  { dataIndex: 'realName', title: $t('system.texts.name'), width: LIST_WIDTH.personName },
  { dataIndex: 'deptName', title: $t('system.texts.department'), width: LIST_WIDTH.deptName },
  { dataIndex: 'status', title: $t('system.texts.status'), width: LIST_WIDTH.status },
]);

// 岗位在账号上维护，这里只查看；调整岗位请到用户编辑。
async function loadMembers() {
  if (!props.post) return;
  loading.value = true;
  const sortRequest = sorting.start();
  try {
    const data = await getUserListApi({
      filters: JSON.stringify({ postId: props.post.id }),
      ...sorting.params,
      page: pagination.current,
      pageSize: pagination.pageSize,
      username: applied.value.keyword || undefined,
    });
    if (!sortRequest.accept()) return;
    members.value = data.items;
    pagination.total = data.total;
  } finally {
    if (sortRequest.finish()) loading.value = false;
  }
}

const {
  sorting,
  applied,
  search: handleSearch,
} = useListQuery({
  filters: () => ({ keyword: keyword.value.trim() }),
  pagination,
  load: loadMembers,
  clearSelection: exportSelection.clearSelection,
});

function handleTableChange(page: { current?: number; pageSize?: number }) {
  pagination.current = page.current ?? 1;
  pagination.pageSize = page.pageSize ?? PAGE_SIZE;
  loadMembers();
}

watch(
  [open, () => props.post?.id],
  ([value]) => {
    members.value = [];
    pagination.total = 0;
    sorting.reset(true);
    if (!value) {
      exportSelection.clearSelection();
      loading.value = false;
      return;
    }
    keyword.value = '';
    handleSearch();
  },
  { immediate: true },
);
</script>

<template>
  <a-drawer
    v-model:open="open"
    :title="$t('system.texts.postMembersArg0', { arg0: post?.name ?? '' })"
    :width="640"
  >
    <a-input-search
      v-model:value="keyword"
      class="mb-3"
      allow-clear
      :placeholder="$t('system.texts.enterAUsername')"
      @search="handleSearch"
    />
    <TableExportScope :selection="exportSelection" v-slot="{ rowSelection }">
      <a-table
        :sorting="sorting"
        sort-resource="user"
        :sort-fields="['username']"
        :row-selection="rowSelection"
        :columns="columns"
        :data-source="members"
        :loading="loading"
        :pagination="pagination"
        :scroll="{ x: 560 }"
        row-key="id"
        size="small"
        @change="handleTableChange"
      >
        <template #bodyCell="{ column, record }">
          <template v-if="column.dataIndex === 'status'">
            <DictTag type="sys_common_status" :value="record.status" />
          </template>
        </template>
      </a-table>
    </TableExportScope>
  </a-drawer>
</template>

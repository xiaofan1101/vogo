<script lang="ts" setup>
import type { PostApi } from '#/api/system/post';
import type { UserApi } from '#/api/system/user';

import { computed, reactive, ref, watch } from 'vue';

import { getUserListApi } from '#/api/system/user';
import DictTag from '#/components/dict-tag.vue';
import { $t } from '#/locales';

defineOptions({ name: 'PostMembers' });

const props = defineProps<{
  post?: Pick<PostApi.Item, 'id' | 'name'>;
}>();

const open = defineModel<boolean>('open', { default: false });

const PAGE_SIZE = 10;
const loading = ref(false);
const members = ref<UserApi.Item[]>([]);
const keyword = ref('');
const pagination = reactive({ current: 1, pageSize: PAGE_SIZE, total: 0 });

const columns = computed(() => [
  { dataIndex: 'username', title: $t('system.texts.username'), width: 160 },
  { dataIndex: 'realName', title: $t('system.texts.name'), width: 140 },
  { dataIndex: 'deptName', title: $t('system.texts.department'), width: 160 },
  { dataIndex: 'status', title: $t('system.texts.status'), width: 90 },
]);

// 岗位在账号上维护，这里只查看；调整岗位请到用户编辑。
async function loadMembers() {
  if (!props.post) return;
  loading.value = true;
  try {
    const data = await getUserListApi({
      filters: JSON.stringify({ postId: props.post.id }),
      page: pagination.current,
      pageSize: pagination.pageSize,
      username: keyword.value.trim() || undefined,
    });
    members.value = data.items;
    pagination.total = data.total;
  } finally {
    loading.value = false;
  }
}

function handleSearch() {
  pagination.current = 1;
  loadMembers();
}

function handleTableChange(page: { current?: number; pageSize?: number }) {
  pagination.current = page.current ?? 1;
  pagination.pageSize = page.pageSize ?? PAGE_SIZE;
  loadMembers();
}

watch(open, (value) => {
  if (!value) return;
  keyword.value = '';
  pagination.current = 1;
  loadMembers();
});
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
    <a-table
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
  </a-drawer>
</template>

<script setup lang="ts">
import type { TablePaginationConfig } from 'ant-design-vue';

import type { IdentityItem, IdentityRun } from '#/api/system/identity-source';

import { computed, reactive, ref, shallowRef, watch } from 'vue';

import { Modal } from 'ant-design-vue';

import { applyIdentitySyncApi, getIdentityItemsApi } from '#/api/system/identity-source';
import { $t } from '#/locales';
import { LIST_WIDTH } from '#/utils/list-column-width';

import { identityField } from '../use-identity-columns';

defineOptions({ name: 'IdentityRunPreviewDialog' });

const props = defineProps<{
  canApply: boolean;
  dataOnly: boolean;
  run?: IdentityRun;
}>();
const emit = defineEmits<{ applied: [sourceId: string] }>();
const open = defineModel<boolean>('open', { default: false });
const t = (key: string) => $t(`identity.${key}`);

const runId = computed(() => (open.value ? props.run?.id : undefined));
const showApply = computed(() => props.canApply && props.run?.status === 'ready');
const preview = shallowRef<{ items: IdentityItem[]; runId: string }>();
const itemsLoading = ref(false);
const itemPaging = reactive({ current: 1, pageSize: 10, total: 0 });
const itemColumns = computed(() => [
  identityField('objectType', 130),
  identityField('name', LIST_WIDTH.name),
  identityField('externalId', 240),
  identityField('action', 120),
  identityField('reason', 260),
]);

// 排队期间读到的空列表不能用于确认已就绪的批次。
const status = computed(() => (open.value ? props.run?.status : undefined));
watch([runId, status], () => {
  itemPaging.current = 1;
  itemPaging.total = 0;
});

watch(
  [runId, () => itemPaging.current, () => itemPaging.pageSize, status],
  async ([id, page, pageSize], _, onCleanup) => {
    itemsLoading.value = Boolean(id);
    if (!id) return;
    // 关闭、切换批次或翻页时，旧请求和已打开的确认框一起失效。
    let current = true;
    onCleanup(() => {
      current = false;
      preview.value = undefined;
    });
    try {
      const data = await getIdentityItemsApi({ runId: id, page, pageSize });
      if (!current) return;
      preview.value = { items: data.items, runId: id };
      itemPaging.total = data.total;
    } catch {
      // 请求层已提示，未成功加载的预览不能应用。
    } finally {
      if (current) itemsLoading.value = false;
    }
  },
  { immediate: true },
);

function changePage(page: TablePaginationConfig) {
  itemPaging.current = page.current ?? 1;
  itemPaging.pageSize = page.pageSize ?? itemPaging.pageSize;
}

function apply() {
  const target = preview.value;
  const sourceId = props.run?.sourceId;
  if (!sourceId || !target || !showApply.value) return;
  Modal.confirm({
    title: t('applyConfirm'),
    content: t(props.dataOnly ? 'hrApplyHint' : 'applyHint'),
    async onOk() {
      if (preview.value !== target || !showApply.value) return;
      await applyIdentitySyncApi(target.runId);
      if (preview.value === target) open.value = false;
      emit('applied', sourceId);
    },
  });
}
</script>

<template>
  <a-modal v-model:open="open" :title="t('changes')" width="min(1050px, 96vw)" :footer="null">
    <a-alert class="mb-4" :message="run?.errorMessage || t('previewHint')" type="info" />
    <a-table
      :columns="itemColumns"
      :data-source="preview?.items ?? []"
      :loading="itemsLoading"
      :pagination="itemPaging"
      :scroll="{ x: 900 }"
      row-key="id"
      @change="changePage"
    >
      <template #bodyCell="{ column, record }">
        <template v-if="column.key === 'action' || column.key === 'objectType'">
          {{ t(record[column.key]) }}
        </template>
      </template>
    </a-table>
    <a-button v-if="showApply" type="primary" :disabled="!preview" @click="apply">
      {{ t('apply') }}
    </a-button>
  </a-modal>
</template>

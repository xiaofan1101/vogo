<script lang="ts" setup>
import type { TenantApi } from '#/api/tenant/tenant';

import { computed, ref, watch } from 'vue';

import { Empty } from 'ant-design-vue';

import { getTenantRenewRecordsApi } from '#/api/tenant/tenant';
import ListPagination from '#/components/list-pagination.vue';
import { $t } from '#/locales';

import TenantRenewTimeline from './renew-timeline.vue';

interface Props {
  open: boolean;
  tenant?: TenantApi.Item;
}

defineOptions({ name: 'TenantRenewRecordsDrawer' });

const props = defineProps<Props>();
const emit = defineEmits<{ 'update:open': [value: boolean] }>();

const PAGE_SIZE = 10;
/** 抽屉放宽，订单号、备注这类长内容有地方换行。 */
const DRAWER_WIDTH = 640;

const loading = ref(false);
const page = ref(1);
const total = ref(0);
const records = ref<TenantApi.RenewRecord[]>([]);

const title = computed(() =>
  props.tenant
    ? `${$t('tenant.list.renewHistory')} - ${props.tenant.name}`
    : $t('tenant.list.renewHistory'),
);

async function load() {
  if (!props.tenant) return;
  loading.value = true;
  try {
    const data = await getTenantRenewRecordsApi(props.tenant.id, page.value, PAGE_SIZE);
    records.value = data.items;
    total.value = data.total;
  } catch {
    // 请求层已提示；保留上一页的内容。
  } finally {
    loading.value = false;
  }
}

watch(
  () => [props.open, props.tenant?.id] as const,
  ([open, tenantId]) => {
    if (!open || !tenantId) return;
    page.value = 1;
    records.value = [];
    total.value = 0;
    load();
  },
  { immediate: true },
);
</script>

<template>
  <a-drawer :open="open" :title="title" :width="DRAWER_WIDTH" @close="emit('update:open', false)">
    <a-spin :spinning="loading">
      <TenantRenewTimeline v-if="records.length > 0" :records="records" />
      <a-empty
        v-else-if="!loading"
        :description="$t('tenant.list.renewRecordsEmpty')"
        :image="Empty.PRESENTED_IMAGE_SIMPLE"
      />
    </a-spin>
    <template v-if="!loading || total > 0" #footer>
      <div class="flex justify-end">
        <ListPagination
          hide-on-single-page
          :loading="loading"
          v-model:current="page"
          :page-size="PAGE_SIZE"
          :total="total"
          size="small"
          @change="load"
        />
      </div>
    </template>
  </a-drawer>
</template>

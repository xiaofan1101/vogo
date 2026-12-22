<script setup lang="ts">
import type { FlowDefinition } from '#/api/flow-center';

import { onMounted, reactive, ref } from 'vue';

import { message } from 'ant-design-vue';

import { getFlowDefinitionApi, getFlowDefinitionsApi, startFlowApi } from '#/api/flow-center';
import BusinessDataView from '#/components/business-data-view.vue';
import FormDrawer from '#/components/form-drawer.vue';
import FormSection from '#/components/form-section.vue';
import ListPagination from '#/components/list-pagination.vue';
import ListSearchActions from '#/components/list-search-actions.vue';
import { useListQuery } from '#/composables/use-list-query';

import FlowForm from './components/flow-form.vue';
import Detail from './components/instance-detail.vue';
import { requestKey, t } from './helpers';
defineOptions({ name: 'FlowLaunch' });
const items = ref<FlowDefinition[]>([]);
const filters = reactive({ keyword: '', category: '' });
const loading = ref(false);
const open = ref(false);
const selected = ref<FlowDefinition>();
const form = ref<Record<string, any>>({});
const request = ref(requestKey());
const detailID = ref('');
const detailOpen = ref(false);
const applying = ref(false);
const info = reactive({ title: '', businessKey: '', priority: 'normal' });
const pagination = reactive({ current: 1, pageSize: 10, total: 0 });
async function load() {
  // 翻页、搜索时响应可能乱序：只认最后发出的请求。
  const isCurrent = beginRequest();
  loading.value = true;
  try {
    const d = await getFlowDefinitionsApi({
      view: 'start',
      ...applied.value,
      page: pagination.current,
      pageSize: pagination.pageSize,
    });
    if (!isCurrent()) return;
    items.value = d.items;
    pagination.total = d.total;
  } finally {
    if (isCurrent()) loading.value = false;
  }
}
const { applied, beginRequest, refresh, search } = useListQuery({
  filters: () => filters,
  load,
  pagination,
});
function reset() {
  filters.keyword = '';
  filters.category = '';
  search();
}
async function launch(id: string) {
  loading.value = true;
  try {
    const d = await getFlowDefinitionApi(id, true);
    selected.value = d.definition;
    form.value = Object.fromEntries(
      d.definition.config.fields.filter((f) => f.type === 'boolean').map((f) => [f.key, false]),
    );
    info.title = d.definition.name;
    info.businessKey = '';
    info.priority = 'normal';
    request.value = requestKey();
    open.value = true;
  } finally {
    loading.value = false;
  }
}
async function submit() {
  if (!selected.value) return;
  applying.value = true;
  try {
    const d = await startFlowApi({
      definitionId: selected.value.id,
      ...info,
      formData: form.value,
      requestKey: request.value,
    });
    message.success(t('started'));
    open.value = false;
    detailID.value = d.id;
    detailOpen.value = true;
  } finally {
    applying.value = false;
  }
}
onMounted(load);
</script>
<template>
  <BusinessDataView :title="t('launch')" :description="t('launchHint')">
    <template #search>
      <a-form layout="inline" @submit.prevent="search">
        <a-form-item :label="t('keyword')">
          <a-input
            v-model:value="filters.keyword"
            :placeholder="t('searchDefinitions')"
            allow-clear
          />
        </a-form-item>
        <a-form-item :label="t('category')">
          <a-input v-model:value="filters.category" :placeholder="t('category')" allow-clear />
        </a-form-item>
        <a-form-item>
          <ListSearchActions :loading="loading" @reset="reset" @refresh="refresh" />
        </a-form-item>
      </a-form>
    </template>
    <a-spin wrapper-class-name="list-page-items" :spinning="loading">
      <a-empty v-if="items.length === 0" :description="t('noLaunchable')" />
      <div class="grid gap-4 md:grid-cols-2 xl:grid-cols-3">
        <article v-for="item in items" :key="item.id" class="flex flex-col rounded-lg border p-5">
          <div class="mb-3 flex items-center justify-between">
            <h2 class="text-base font-semibold">{{ item.name }}</h2>
            <a-tag color="blue">{{ item.category || t('uncategorized') }}</a-tag>
          </div>
          <p class="min-h-12 flex-1 text-muted-foreground">
            {{ item.description || t('noDescription') }}
          </p>
          <div class="mt-5 flex items-center justify-between">
            <span class="text-xs text-muted-foreground">{{ item.code }}</span>
            <a-button type="primary" @click="launch(item.id)">{{ t('launch') }}</a-button>
          </div>
        </article>
      </div>
    </a-spin>
    <ListPagination
      :loading="loading"
      v-model:current="pagination.current"
      v-model:page-size="pagination.pageSize"
      :total="pagination.total"
      class="mt-5 text-end"
      @change="load"
    />
    <FormDrawer
      v-model:open="open"
      :title="selected?.name ?? ''"
      :confirm-loading="applying"
      :ok-text="t('submit')"
      :mask-closable="false"
      @ok="submit"
      icon="lucide:workflow"
    >
      <a-alert class="mb-5" type="info" :message="t('submitHint')" />
      <a-form layout="vertical">
        <FormSection>
          <a-form-item class="field-wide" :label="t('title')" required>
            <a-input v-model:value="info.title" :maxlength="128" />
          </a-form-item>

          <a-form-item :label="t('businessKey')">
            <a-input v-model:value="info.businessKey" :maxlength="128" />
          </a-form-item>
          <a-form-item :label="t('priority')">
            <a-select
              v-model:value="info.priority"
              :options="
                ['normal', 'urgent', 'critical'].map((value) => ({ value, label: t(value) }))
              "
            />
          </a-form-item>
        </FormSection>
      </a-form>
      <FlowForm
        v-if="selected"
        class="mt-4"
        v-model:value="form"
        :fields="selected.config.fields"
      />
    </FormDrawer>
    <Detail v-model:open="detailOpen" :id="detailID" />
  </BusinessDataView>
</template>

<script lang="ts" setup>
import type { ProfilingApi } from '#/api/profiling';

import { computed, ref, watch } from 'vue';

import { getProfilingAnalysisApi } from '#/api/profiling';

import FlameGraph from './flame-graph.vue';
import {
  formatPercent,
  formatProfilingTime,
  formatSampleValue,
  profileTypeLabel,
  shortFunctionName,
  stackTitle,
  t,
  windowSummary,
} from './options';

defineOptions({ name: 'ProfilingAnalysisDrawer' });

const props = defineProps<{ profile?: ProfilingApi.Item; scope: ProfilingApi.Scope }>();
const emit = defineEmits<{ download: [item: ProfilingApi.Item] }>();

const visible = defineModel<boolean>('open', { default: false });
const loading = ref(false);
const item = ref<ProfilingApi.Item>();
const profileType = ref<ProfilingApi.ProfileType>('cpu');
const analysis = ref<ProfilingApi.Analysis>();
const activeTab = ref('flame');
let requestVersion = 0;

const unit = computed(() => analysis.value?.unit ?? 'count');
const total = computed(() => analysis.value?.total ?? 0);
const hasStacks = computed(() => profileType.value === 'goroutine');
const typeOptions = computed(() =>
  (item.value?.profileTypes ?? []).map((type) => ({ label: profileTypeLabel(type), value: type })),
);
const sampleOptions = computed(() =>
  (analysis.value?.sampleTypes ?? []).map((sampleType, index) => ({
    label: t('sampleTypeOption', { type: sampleType.type, unit: sampleType.unit }),
    value: index,
  })),
);

const topColumns = computed(() => [
  { dataIndex: 'name', ellipsis: true, key: 'name', title: t('function'), width: 360 },
  {
    dataIndex: 'flat',
    key: 'flat',
    sorter: (a: ProfilingApi.TopItem, b: ProfilingApi.TopItem) => a.flat - b.flat,
    title: t('flat'),
    width: 170,
  },
  {
    dataIndex: 'cum',
    key: 'cum',
    sorter: (a: ProfilingApi.TopItem, b: ProfilingApi.TopItem) => a.cum - b.cum,
    title: t('cum'),
    width: 170,
  },
]);

async function load(sampleIndex: number) {
  if (!item.value) return;
  const version = ++requestVersion;
  loading.value = true;
  try {
    const data = await getProfilingAnalysisApi(
      props.scope,
      item.value.id,
      profileType.value,
      sampleIndex,
    );
    if (version === requestVersion) analysis.value = data;
  } finally {
    if (version === requestVersion) loading.value = false;
  }
}

function selectType(type: ProfilingApi.ProfileType) {
  profileType.value = type;
  analysis.value = undefined;
  activeTab.value = type === 'goroutine' ? 'stacks' : 'flame';
  void load(-1);
}

watch(visible, (value) => {
  const profile = props.profile;
  if (!value || !profile) return;
  item.value = profile;
  selectType(profile.profileTypes[0] ?? 'cpu');
});
</script>

<template>
  <a-drawer
    v-model:open="visible"
    destroy-on-close
    :title="item ? t('analysisTitle', { name: item.targetName }) : ''"
    width="min(1200px, 92vw)"
  >
    <template #extra>
      <a-button v-if="item" @click="item && emit('download', item)">
        {{ $t('operations.common.download') }}
      </a-button>
    </template>
    <div v-if="item" class="mb-4 flex flex-wrap items-center gap-x-6 gap-y-3 text-sm">
      <a-radio-group
        button-style="solid"
        data-test="profiling-type-switch"
        :options="typeOptions"
        option-type="button"
        :value="profileType"
        @change="
          (event: { target: { value?: unknown } }) =>
            selectType(event.target.value as ProfilingApi.ProfileType)
        "
      />
      <span v-if="windowSummary(item)">{{ windowSummary(item) }}</span>
      <span class="text-muted-foreground">{{ formatProfilingTime(item.createdAt) }}</span>
      <span v-if="analysis" data-test="profiling-total">
        {{ t('total', { value: formatSampleValue(total, unit) }) }}
      </span>
      <a-select
        v-if="sampleOptions.length > 1 && analysis"
        class="min-w-[220px]"
        data-test="profiling-sample-type"
        :options="sampleOptions"
        :value="analysis.sampleIndex"
        @change="(value: unknown) => load(Number(value))"
      />
    </div>
    <a-spin :spinning="loading">
      <a-empty v-if="analysis && total === 0" :description="t('emptyProfile')" />
      <a-tabs v-else-if="analysis" v-model:active-key="activeTab">
        <a-tab-pane v-if="analysis.flame" key="flame" :tab="t('flameTab')">
          <FlameGraph :root="analysis.flame" :unit="unit" />
        </a-tab-pane>
        <a-tab-pane key="top" :tab="t('topTab')">
          <a-table
            :columns="topColumns"
            :data-source="analysis.top"
            :pagination="{ defaultPageSize: 50, showSizeChanger: true }"
            row-key="name"
            :scroll="{ x: 'max-content' }"
            size="small"
          >
            <template #bodyCell="{ column, record }">
              <template v-if="column.key === 'name'">
                <a-tooltip :title="record.name">
                  <span class="font-mono text-xs">{{ shortFunctionName(record.name) }}</span>
                </a-tooltip>
              </template>
              <template v-else-if="column.key === 'flat' || column.key === 'cum'">
                {{ formatSampleValue(record[column.key], unit) }}
                <span class="ms-1 text-muted-foreground">
                  {{ formatPercent(record[column.key], total) }}
                </span>
              </template>
            </template>
          </a-table>
        </a-tab-pane>
        <a-tab-pane v-if="hasStacks" key="stacks" :tab="t('stacksTab')">
          <a-collapse data-test="profiling-stacks">
            <a-collapse-panel v-for="(stack, index) in analysis.stacks" :key="index">
              <template #header>
                <span class="me-2 font-medium">
                  {{ t('goroutineCount', { count: stack.count }) }}
                </span>
                <span class="font-mono text-xs">{{ stackTitle(stack.frames) }}</span>
              </template>
              <pre class="m-0 overflow-x-auto whitespace-pre text-xs leading-5" dir="ltr">{{
                stack.frames.join('\n')
              }}</pre>
            </a-collapse-panel>
          </a-collapse>
        </a-tab-pane>
      </a-tabs>
    </a-spin>
  </a-drawer>
</template>

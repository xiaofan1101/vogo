<script lang="ts" setup>
import type { JobCenterApi } from '#/api/job-center';

import { computed, onMounted, ref } from 'vue';
import { useRouter } from 'vue-router';

import { useAccess } from '@vben/access';
import { formatDateTime } from '@vben/utils';

import { getExecutionsApi, getJobCenterOverviewApi } from '#/api/job-center';
import BusinessDataView from '#/components/business-data-view.vue';
import { $t } from '#/locales';

import { formatDuration, statusColor, statusText } from '../shared';

defineOptions({ name: 'JobCenterOverview' });

const router = useRouter();
const { hasAccessByCodes } = useAccess();
const canList = computed(() => hasAccessByCodes(['job-center:execution:list']));
const canListJobs = computed(() => hasAccessByCodes(['job-center:job:list']));
const loading = ref(false);
const errorMessage = ref('');
const overview = ref<JobCenterApi.OverviewResult>();
const recent = ref<JobCenterApi.Execution[]>([]);
const recentFailed = ref(false);
const oldest = ref<JobCenterApi.Execution>();
const queueFailed = ref(false);
async function loadOldest() {
  queueFailed.value = false;
  try {
    const data = await getExecutionsApi({ page: 1, pageSize: 1, status: 'queued' });
    oldest.value = data.items[0];
  } catch {
    queueFailed.value = true;
  }
}
async function loadRecent() {
  recentFailed.value = false;
  try {
    const data = await getExecutionsApi({
      ...today.value,
      page: 1,
      pageSize: 5,
      status: 'abnormal',
    });
    recent.value = data.items;
  } catch {
    recentFailed.value = true;
  }
}

const today = computed(() => ({
  createdFrom: overview.value?.todayFrom,
  createdTo: overview.value?.todayTo,
}));
const outcomes = computed(
  () =>
    [
      { status: 'succeeded', count: overview.value?.todaySuccessCount },
      { status: 'failed', count: overview.value?.todayFailedCount },
      { status: 'timed_out', count: overview.value?.todayTimedOutCount },
    ] as const,
);
const successRate = computed(() => {
  const total = outcomes.value.reduce((sum, row) => sum + (row.count ?? 0), 0);
  return total
    ? `${String(Number((((overview.value?.todaySuccessCount ?? 0) / total) * 100).toFixed(1)))}%`
    : '—';
});
const peak = computed(() =>
  Math.max(1, ...(overview.value?.trend ?? []).map((item) => item.total)),
);
const counts = computed(() => [
  {
    label: $t('task-center.overview.todayExecutions'),
    value: overview.value?.todayExecutionCount,
    query: today.value,
  },
  {
    label: $t('task-center.status.queued'),
    value: overview.value?.queuedExecutionCount,
    query: { status: 'queued' },
  },
  {
    label: $t('task-center.overview.runningExecutions'),
    value: overview.value?.runningExecutionCount,
    query: { status: 'active' },
  },
]);

function bucketLabel(point: JobCenterApi.OverviewResult['trend'][number]) {
  return [
    point.from.slice(11, 16),
    `${$t('task-center.overview.todayExecutions')} ${point.total}`,
    `${$t('task-center.status.abnormal')} ${point.abnormal ?? '—'}`,
  ].join(' · ');
}

function openExecutions(query: Record<string, string | undefined>) {
  if (canList.value) void router.push({ path: '/task-center/executions', query });
}
async function loadData() {
  if (loading.value) return;
  loading.value = true;
  errorMessage.value = '';
  try {
    overview.value = await getJobCenterOverviewApi();
    recent.value = [];
    recentFailed.value = false;
    oldest.value = undefined;
    queueFailed.value = false;
    if (canList.value) {
      const current = overview.value;
      await Promise.all([
        current.queuedExecutionCount && loadOldest(),
        current.todayExecutionCount !== undefined &&
          (current.todayFailedCount || current.todayTimedOutCount) &&
          loadRecent(),
      ]);
    }
  } catch {
    errorMessage.value = $t('task-center.common.loadFailed');
  } finally {
    loading.value = false;
  }
}

onMounted(loadData);
</script>

<template>
  <BusinessDataView :title="$t('task-center.overview.title')">
    <template #extra>
      <a-button :loading="loading" @click="loadData">{{ $t('common.refresh') }}</a-button>
    </template>
    <a-alert v-if="errorMessage" class="mb-4" :message="errorMessage" show-icon type="error" />
    <a-skeleton v-if="loading && !overview" active />
    <div v-else-if="overview" class="space-y-4">
      <a-card size="small">
        <div class="grid grid-cols-2 gap-4 p-2 lg:grid-cols-5">
          <div v-for="metric in counts" :key="metric.label">
            <div class="text-muted-foreground mb-1">{{ metric.label }}</div>
            <button
              v-if="canList && metric.value !== undefined"
              type="button"
              class="text-primary text-2xl font-semibold tabular-nums hover:underline"
              :aria-label="`${metric.label} ${metric.value}`"
              @click="openExecutions(metric.query)"
            >
              {{ metric.value }}
            </button>
            <span v-else class="text-2xl font-semibold tabular-nums">{{
              metric.value ?? '—'
            }}</span>
          </div>
          <div>
            <div class="text-muted-foreground mb-1">
              {{ $t('task-center.overview.enabledJobs') }}
            </div>
            <button
              v-if="canListJobs"
              type="button"
              class="text-primary text-2xl font-semibold tabular-nums hover:underline"
              :aria-label="`${$t('task-center.overview.enabledJobs')} ${overview.enabledJobCount ?? '—'} / ${overview.jobCount}`"
              @click="router.push('/task-center/jobs')"
            >
              {{ overview.enabledJobCount ?? '—' }} / {{ overview.jobCount }}
            </button>
            <span v-else class="text-2xl font-semibold tabular-nums"
              >{{ overview.enabledJobCount ?? '—' }} / {{ overview.jobCount }}</span
            >
          </div>
          <div>
            <div class="text-muted-foreground mb-1">
              {{ $t('task-center.overview.onlineAgents') }}
            </div>
            <span class="text-2xl font-semibold tabular-nums"
              >{{ overview.onlineAgentCount ?? '—' }} / {{ overview.agentCount }}</span
            >
          </div>
        </div>
        <div
          v-if="canList && (oldest || queueFailed)"
          class="mt-2 flex flex-wrap items-center gap-2 border-t px-2 pt-3 text-sm"
        >
          <span class="text-muted-foreground">{{ $t('task-center.overview.oldest') }}</span>
          <a-alert v-if="queueFailed" :message="$t('task-center.common.loadFailed')" type="warning">
            <template #action
              ><a-button size="small" @click="loadOldest">{{
                $t('common.refresh')
              }}</a-button></template
            >
          </a-alert>
          <button
            v-else-if="oldest"
            type="button"
            class="text-primary max-w-full truncate font-medium hover:underline"
            @click="openExecutions({ executionId: oldest.id })"
          >
            {{ oldest.jobName || oldest.id }}
          </button>
          <span v-if="oldest?.queuedMs !== undefined" class="tabular-nums">{{
            formatDuration(oldest.queuedMs)
          }}</span>
          <span v-if="oldest?.createdAt" class="text-muted-foreground text-xs tabular-nums">{{
            formatDateTime(oldest.createdAt)
          }}</span>
        </div>
      </a-card>
      <div class="grid gap-4 lg:grid-cols-3">
        <a-card class="lg:col-span-2" :title="$t('task-center.overview.trend')" size="small">
          <div class="flex flex-wrap gap-4 text-xs">
            <span
              ><i class="bg-primary me-1 inline-block size-2 rounded-sm"></i
              >{{ $t('task-center.overview.todayExecutions') }}</span
            >
            <span
              ><i class="me-1 inline-block size-2 rounded-sm bg-orange-500"></i
              >{{ $t('task-center.status.abnormal') }}</span
            >
            <span class="text-muted-foreground ms-auto"
              >{{ overview.todayFrom.slice(0, 10) }} · UTC{{
                overview.todayFrom.slice(19).replace('Z', '')
              }}</span
            >
          </div>
          <div class="mt-3 flex gap-1" dir="ltr">
            <a-tooltip
              v-for="(point, index) in overview.trend"
              :key="point.from"
              :title="bucketLabel(point)"
            >
              <button
                type="button"
                class="group min-w-0 flex-1"
                :disabled="!canList || !point.total"
                :aria-label="bucketLabel(point)"
                @click="openExecutions({ createdFrom: point.from, createdTo: point.to })"
              >
                <span class="bg-muted relative block h-32 overflow-hidden rounded-sm">
                  <span
                    class="bg-primary/70 absolute inset-x-0 bottom-0 group-hover:bg-primary"
                    :style="{ height: `${(point.total / peak) * 100}%` }"
                  ></span>
                  <span
                    class="absolute inset-x-0 bottom-0 bg-orange-500"
                    :style="{ height: `${((point.abnormal ?? 0) / peak) * 100}%` }"
                  ></span>
                </span>
                <span class="text-muted-foreground mt-1 block h-4 text-xs tabular-nums">{{
                  index % 3 === 0 ? point.from.slice(11, 13) : ''
                }}</span>
              </button>
            </a-tooltip>
          </div>
        </a-card>
        <a-card :title="$t('task-center.overview.successRate')" size="small">
          <div class="mb-2 text-3xl font-semibold tabular-nums">{{ successRate }}</div>
          <div
            v-for="item in outcomes"
            :key="item.status"
            class="flex items-center justify-between py-1"
          >
            <a-tag :color="statusColor(item.status)">{{ statusText(item.status) }}</a-tag>
            <button
              v-if="
                canList && item.count !== undefined && overview.todayExecutionCount !== undefined
              "
              type="button"
              class="text-primary font-semibold tabular-nums hover:underline"
              :aria-label="`${statusText(item.status)} ${item.count}`"
              :data-status="item.status"
              @click="openExecutions({ ...today, status: item.status })"
            >
              {{ item.count }}
            </button>
            <span v-else>{{ item.count ?? '—' }}</span>
          </div>
          <div class="text-muted-foreground mt-1 text-xs">
            {{ $t('task-center.overview.rateHint') }}
          </div>
        </a-card>
      </div>
      <div
        v-if="
          canList &&
          overview.todayFailedCount !== undefined &&
          overview.todayExecutionCount !== undefined
        "
        class="grid gap-4 lg:grid-cols-3"
      >
        <a-card class="lg:col-span-2" size="small" :title="$t('task-center.overview.recent')">
          <a-alert v-if="recentFailed" :message="$t('task-center.common.loadFailed')" type="warning"
            ><template #action
              ><a-button size="small" @click="loadRecent">{{
                $t('common.refresh')
              }}</a-button></template
            ></a-alert
          >
          <a-empty v-else-if="!recent.length" :description="$t('task-center.common.empty')" />
          <button
            v-for="item in recent"
            :key="item.id"
            type="button"
            class="hover:bg-muted flex w-full items-center gap-2 rounded p-2 text-start"
            @click="openExecutions({ executionId: item.id })"
          >
            <a-tag :color="statusColor(item.status)">{{ statusText(item.status) }}</a-tag>
            <span class="min-w-0 flex-1">
              <span class="text-primary block truncate">{{ item.jobName || item.id }}</span>
              <span class="text-muted-foreground block truncate text-xs" :title="item.error">{{
                item.error || item.id
              }}</span>
            </span>
            <span class="text-muted-foreground text-xs tabular-nums">{{
              formatDateTime(item.createdAt)
            }}</span>
          </button>
        </a-card>
        <a-card size="small" :title="$t('task-center.overview.ranking')">
          <a-empty
            v-if="!overview.failureRanking?.length"
            :description="$t('task-center.common.empty')"
          />
          <button
            v-for="(row, index) in overview.failureRanking"
            :key="row.jobId"
            :disabled="!row.jobId"
            type="button"
            class="hover:bg-muted flex w-full items-center gap-3 rounded px-2 py-3 text-start"
            @click="openExecutions({ ...today, status: 'abnormal', jobId: row.jobId })"
          >
            <span class="text-muted-foreground">{{ index + 1 }}</span
            ><span class="text-primary flex-1 truncate" :title="row.jobName">{{
              row.jobName || row.jobId || '—'
            }}</span>
            <strong class="tabular-nums">{{ row.failures }}</strong>
          </button>
        </a-card>
      </div>
    </div>
  </BusinessDataView>
</template>

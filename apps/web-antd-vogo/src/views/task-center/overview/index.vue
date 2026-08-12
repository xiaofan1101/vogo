<script lang="ts" setup>
import { computed, onMounted, ref } from 'vue';

import { IconifyIcon } from '@vben/icons';

import { getJobCenterOverviewApi, type JobCenterApi } from '#/api/job-center';
import { $t } from '#/locales';

defineOptions({ name: 'TaskCenterOverview' });

const loading = ref(false);
const errorMessage = ref('');
const overview = ref<JobCenterApi.OverviewResult>();

const successRate = computed(() => {
  const total = overview.value?.todayExecutionCount || 0;
  return total > 0
    ? Number((((overview.value?.todaySuccessCount || 0) / total) * 100).toFixed(1))
    : 0;
});

const agentOnlineRate = computed(() => {
  const total = overview.value?.agentCount || 0;
  return total > 0
    ? Number((((overview.value?.onlineAgentCount || 0) / total) * 100).toFixed(1))
    : 0;
});

async function loadData() {
  loading.value = true;
  errorMessage.value = '';
  try {
    overview.value = await getJobCenterOverviewApi();
  } catch {
    errorMessage.value = $t('task-center.common.loadFailed');
  } finally {
    loading.value = false;
  }
}

onMounted(loadData);
</script>

<template>
  <div class="p-4">
    <div class="mb-4 flex items-center justify-between">
      <div>
        <h1 class="text-xl font-semibold">{{ $t('task-center.overview.title') }}</h1>
      </div>
      <a-button :loading="loading" @click="loadData">
        <template #icon><IconifyIcon icon="lucide:refresh-cw" /></template>
        {{ $t('task-center.common.refresh') }}
      </a-button>
    </div>

    <a-alert v-if="errorMessage" class="mb-4" :message="errorMessage" show-icon type="error" />

    <a-skeleton v-if="loading && !overview" active />
    <template v-else-if="overview">
      <a-row :gutter="[16, 16]">
        <a-col :md="12" :sm="12" :xl="6" :xs="24">
          <a-card>
            <a-statistic
              :title="$t('task-center.overview.enabledJobs')"
              :value="overview.enabledJobCount"
              :suffix="`/ ${overview.jobCount}`"
            />
          </a-card>
        </a-col>
        <a-col :md="12" :sm="12" :xl="6" :xs="24">
          <a-card>
            <a-statistic
              :title="$t('task-center.overview.onlineAgents')"
              :value="overview.onlineAgentCount"
              :suffix="`/ ${overview.agentCount}`"
            />
          </a-card>
        </a-col>
        <a-col :md="12" :sm="12" :xl="6" :xs="24">
          <a-card>
            <a-statistic
              :title="$t('task-center.overview.runningExecutions')"
              :value="overview.runningExecutionCount"
            />
          </a-card>
        </a-col>
        <a-col :md="12" :sm="12" :xl="6" :xs="24">
          <a-card>
            <a-statistic
              :title="$t('task-center.overview.todayExecutions')"
              :value="overview.todayExecutionCount"
            />
          </a-card>
        </a-col>
      </a-row>

      <a-row class="mt-4" :gutter="[16, 16]">
        <a-col :lg="12" :xs="24">
          <a-card :title="$t('task-center.overview.successRate')">
            <a-progress
              :percent="successRate"
              :status="overview.todayFailedCount > 0 ? 'normal' : 'success'"
            />
            <a-descriptions class="mt-4" :column="2" size="small">
              <a-descriptions-item :label="$t('task-center.status.succeeded')">
                {{ overview.todaySuccessCount }}
              </a-descriptions-item>
              <a-descriptions-item :label="$t('task-center.status.failed')">
                {{ overview.todayFailedCount }}
              </a-descriptions-item>
            </a-descriptions>
          </a-card>
        </a-col>
        <a-col :lg="12" :xs="24">
          <a-card :title="$t('task-center.overview.onlineAgents')">
            <a-progress :percent="agentOnlineRate" />
            <a-descriptions class="mt-4" :column="2" size="small">
              <a-descriptions-item :label="$t('task-center.status.online')">
                {{ overview.onlineAgentCount }}
              </a-descriptions-item>
              <a-descriptions-item :label="$t('task-center.status.offline')">
                {{ overview.agentCount - overview.onlineAgentCount }}
              </a-descriptions-item>
            </a-descriptions>
          </a-card>
        </a-col>
      </a-row>

      <a-empty
        v-if="overview.jobCount === 0 && overview.agentCount === 0"
        class="mt-8"
        :description="$t('task-center.common.empty')"
      />
    </template>
    <a-empty v-else :description="$t('task-center.common.empty')" />
  </div>
</template>

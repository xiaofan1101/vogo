<script lang="ts" setup>
import { onMounted, ref } from 'vue';

import { getJobOptionsApi, type JobCenterApi } from '#/api/job-center';
import BusinessDataView from '#/components/business-data-view.vue';
import { $t } from '#/locales';

import AlertEventsPanel from './events-panel.vue';
import AlertRulesPanel from './rules-panel.vue';

defineOptions({ name: 'TaskCenterAlerts' });

const loading = ref(false);
const errorMessage = ref('');
const jobs = ref<JobCenterApi.JobOption[]>([]);

async function loadJobs() {
  loading.value = true;
  errorMessage.value = '';
  try {
    jobs.value = (await getJobOptionsApi()).items;
  } catch {
    errorMessage.value = $t('task-center.common.loadFailed');
  } finally {
    loading.value = false;
  }
}

onMounted(loadJobs);
</script>

<template>
  <BusinessDataView
    resource="job-center:alert"
    :resources="['job-center:alert', 'job-center:alert-event']"
    @restored="loadJobs"
  >
    <div class="p-4">
      <h1 class="mb-4 text-xl font-semibold">{{ $t('task-center.alertRules.title') }}</h1>
      <a-alert v-if="errorMessage" class="mb-4" :message="errorMessage" show-icon type="error" />
      <a-card :loading="loading" class="mb-4">
        <AlertRulesPanel :jobs="jobs" />
      </a-card>
      <a-card :loading="loading">
        <AlertEventsPanel :jobs="jobs" />
      </a-card>
    </div>
  </BusinessDataView>
</template>

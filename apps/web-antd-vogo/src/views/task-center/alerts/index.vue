<script lang="ts" setup>
import { onMounted, ref } from 'vue';

import { getJobOptionsApi, type JobCenterApi } from '#/api/job-center';
import BusinessDataView from '#/components/business-data-view.vue';
import { useFieldAccess } from '#/composables/use-field-access';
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

useFieldAccess('job-center:alert');
</script>

<template>
  <BusinessDataView
    :title="$t('task-center.alertRules.title')"
    resource="job-center:alert"
    :resources="['job-center:alert', 'job-center:alert-event']"
    @restored="loadJobs"
  >
    <div class="px-5 py-4">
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

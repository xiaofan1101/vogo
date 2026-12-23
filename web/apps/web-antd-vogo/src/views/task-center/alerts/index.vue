<script lang="ts" setup>
import type { JobCenterApi } from '#/api/job-center';

import { onMounted, ref } from 'vue';

import { getJobOptionsApi } from '#/api/job-center';
import BusinessDataView from '#/components/business-data-view.vue';
import { useFieldAccess } from '#/composables/use-field-access';
import { $t } from '#/locales';

import AlertEventsPanel from './events-panel.vue';
import AlertRulesPanel from './rules-panel.vue';

defineOptions({ name: 'JobCenterAlerts' });

const errorMessage = ref('');
const jobs = ref<JobCenterApi.JobOption[]>([]);

async function loadJobs() {
  errorMessage.value = '';
  try {
    const data = await getJobOptionsApi();
    jobs.value = data.items;
  } catch {
    errorMessage.value = $t('task-center.common.loadFailed');
  }
}

onMounted(loadJobs);

useFieldAccess('job-center:alert');
</script>

<template>
  <BusinessDataView
    :title="$t('navigation.JobCenterAlerts')"
    resource="job-center:alert"
    :resources="['job-center:alert', 'job-center:alert-event']"
    @restored="loadJobs"
  >
    <a-alert v-if="errorMessage" class="mb-4" :message="errorMessage" show-icon type="error" />
    <h2 class="mb-3 text-base font-semibold">{{ $t('task-center.alertRules.title') }}</h2>
    <AlertRulesPanel :jobs="jobs" />
    <AlertEventsPanel class="mt-6" :jobs="jobs" />
  </BusinessDataView>
</template>

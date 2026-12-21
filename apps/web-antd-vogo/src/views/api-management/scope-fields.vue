<script setup lang="ts">
import type { APIScope, APIScopeNames } from '#/api/open-api';

import { computed, onMounted, watch } from 'vue';

import { getAPIBindingOptionsApi } from '#/api/open-api';
import { useRemoteOptions } from '#/composables/use-remote-options';
import { $t } from '#/locales';

defineOptions({ name: 'APIBusinessScope' });
/** codes 是要授权的接口：授权触发任务时才显示任务，不传时总是显示。names 是已选任务的名称，回显用。 */
const props = defineProps<{ codes?: string[]; names?: APIScopeNames; value: APIScope }>();
const emit = defineEmits<{ change: [APIScope] }>();
const t = (key: string) => $t(`api-management.${key}`);
const chosen = (value: string) => (value && value !== '0' ? [value] : []);

const jobs = useRemoteOptions(
  async (keyword) => {
    const { items } = await getAPIBindingOptionsApi('job', keyword);
    return items.map((item) => ({ label: item.name, value: item.id }));
  },
  // 已选任务可能不在第一页搜索结果里：按服务端给的名称补上，查不到名称（任务已删除）时显示编号。
  async (values) => {
    const label = props.names?.jobName;
    const value = props.value.jobId;
    return values.includes(value) && label ? [{ label, value }] : [];
  },
);
const { optionsWith: jobOptions, search: searchJobs } = jobs;

const showJob = computed(() => !props.codes || props.codes.includes('openapi:job:trigger'));

function update(jobId: string | undefined) {
  emit('change', { ...props.value, jobId: jobId ?? '0' });
}
function loadJobs() {
  void jobs.resolve(chosen(props.value.jobId));
  void searchJobs();
}
watch(showJob, (visible) => visible && loadJobs());
onMounted(() => {
  if (showJob.value) loadJobs();
});
</script>
<template>
  <div class="api-scope-fields">
    <a-form-item v-if="showJob" :label="t('job')" :extra="t('jobScopeHelp')">
      <a-select
        :value="value.jobId === '0' ? undefined : value.jobId"
        allow-clear
        show-search
        :filter-option="false"
        :options="jobOptions(chosen(value.jobId))"
        :placeholder="t('selectJob')"
        @search="searchJobs"
        @change="update($event as string | undefined)"
      />
    </a-form-item>
  </div>
</template>

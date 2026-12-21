<script setup lang="ts">
import type { APIOption, APIScope } from '#/api/open-api';

import { onMounted, ref } from 'vue';

import { getAPIBindingOptionsApi } from '#/api/open-api';
import { $t } from '#/locales';
defineOptions({ name: 'APIBusinessScope' });
const props = defineProps<{ kind?: string; value: APIScope }>();
const emit = defineEmits<{ change: [APIScope] }>();
const jobs = ref<APIOption[]>([]);
const t = (key: string) => $t(`api-management.${key}`);
const options = (items: APIOption[]) => items.map((item) => ({ label: item.name, value: item.id }));
let request = 0;
async function load(keyword = '') {
  const sequence = ++request;
  const result = await getAPIBindingOptionsApi('job', keyword);
  if (request === sequence) jobs.value = result.items;
}
function update(value: string | undefined) {
  emit('change', { ...props.value, jobId: value ?? '0' });
}
onMounted(() => load());
</script>
<template>
  <div class="api-scope-fields">
    <a-form-item
      v-if="!kind || kind === 'openapi:job:trigger'"
      :label="t('job')"
      :extra="t('jobScopeHelp')"
    >
      <a-select
        :value="value.jobId === '0' ? undefined : value.jobId"
        allow-clear
        show-search
        :filter-option="false"
        :options="options(jobs)"
        :placeholder="t('selectJob')"
        @search="load($event)"
        @change="update($event as string)"
      />
    </a-form-item>
  </div>
</template>

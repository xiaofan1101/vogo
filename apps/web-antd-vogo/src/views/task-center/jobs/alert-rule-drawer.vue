<script lang="ts" setup>
import type { JobCenterApi } from '#/api/job-center';

import { $t } from '#/locales';

import AlertRulesPanel from '../alerts/rules-panel.vue';

defineOptions({ name: 'TaskAlertRuleDrawer' });

defineProps<{ jobs: JobCenterApi.JobOption[] }>();
const open = defineModel<boolean>('open', { default: false });
</script>

<template>
  <a-drawer
    v-model:open="open"
    :destroy-on-close="true"
    :title="$t('task-center.alertRules.title')"
    width="min(900px, 96vw)"
  >
    <AlertRulesPanel v-if="open" :jobs="jobs" />
  </a-drawer>
</template>

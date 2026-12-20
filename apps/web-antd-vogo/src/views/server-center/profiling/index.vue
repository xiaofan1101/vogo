<script lang="ts" setup>
import BusinessDataView from '#/components/business-data-view.vue';
import ProfilingPanel from '#/components/profiling/profiling-panel.vue';
import { $t } from '#/locales';

defineOptions({ name: 'ServerProfiling' });
</script>

<template>
  <BusinessDataView
    :description="$t('operations.profiling.serverDescription')"
    :title="$t('operations.profiling.serverTitle')"
  >
    <ProfilingPanel scope="server" />
  </BusinessDataView>
</template>

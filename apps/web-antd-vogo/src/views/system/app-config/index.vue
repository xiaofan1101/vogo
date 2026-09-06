<script lang="ts" setup>
import BusinessDataView from '#/components/business-data-view.vue';

import AppConfigTable from './components/app-config-table.vue';

defineOptions({ name: 'AppConfigManagement' });
</script>

<template>
  <BusinessDataView resource="system:app-config">
    <AppConfigTable :title="$t('system.texts.applicationConfiguration')" />
  </BusinessDataView>
</template>

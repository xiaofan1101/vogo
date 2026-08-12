<script lang="ts" setup>
import AppConfigTable from './components/app-config-table.vue';

defineOptions({ name: 'AppConfigManagement' });
</script>

<template>
  <AppConfigTable :title="$t('system.texts.applicationConfiguration')" />
</template>

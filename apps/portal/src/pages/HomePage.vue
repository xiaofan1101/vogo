<script lang="ts" setup>
import { onMounted } from 'vue';

import { useSite } from '../site/use-site';

defineOptions({ name: 'PortalHomePage' });

const { load, siteName, state } = useSite();

onMounted(load);
</script>

<template>
  <main :aria-busy="state.loading">
    <h1>{{ siteName() }}</h1>
  </main>
</template>

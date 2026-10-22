<script lang="ts" setup>
import { computed } from 'vue';

import { useSite } from '../site/use-site';
import { templateRegistry } from '../templates/registry';

defineOptions({ name: 'PortalHomePage' });

const { state } = useSite();
const Home = computed(() => templateRegistry[state.template].Home);
</script>

<template>
  <p v-if="state.error" class="page empty-state" role="alert">{{ state.error }}</p>
  <component :is="Home" v-else-if="state.loaded" />
  <div v-else class="page" :aria-busy="state.loading"></div>
</template>

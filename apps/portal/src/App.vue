<script lang="ts" setup>
import { computed, onMounted } from 'vue';

import { useMember } from './member/use-member';
import { useSite } from './site/use-site';
import { templateRegistry } from './templates/registry';

defineOptions({ name: 'PortalApp' });

const site = useSite();
const member = useMember();
const Layout = computed(() => templateRegistry[site.state.template].Layout);

onMounted(() => {
  void site.load();
  void member.load();
});
</script>

<template>
  <component :is="Layout">
    <RouterView />
  </component>
</template>

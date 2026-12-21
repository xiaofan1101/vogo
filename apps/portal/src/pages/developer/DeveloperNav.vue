<script lang="ts" setup>
import { computed } from 'vue';
import { useRoute } from 'vue-router';

import { developerCopy as d } from '../../copy';

defineOptions({ name: 'PortalDeveloperNav' });

const route = useRoute();
// 文档详情、应用详情不是嵌套路由，按路径前缀高亮所属的栏目。
const section = computed(() => {
  if (route.path.startsWith('/developers/apps')) return 'apps';
  if (route.path.startsWith('/developers/profile')) return 'profile';
  return 'docs';
});
</script>

<template>
  <nav class="developer-nav" :aria-label="d.title">
    <RouterLink :class="{ active: section === 'docs' }" to="/developers">{{ d.docs }}</RouterLink>
    <RouterLink :class="{ active: section === 'apps' }" to="/developers/apps">
      {{ d.myApps }}
    </RouterLink>
    <RouterLink :class="{ active: section === 'profile' }" to="/developers/profile">
      {{ d.profile }}
    </RouterLink>
  </nav>
</template>

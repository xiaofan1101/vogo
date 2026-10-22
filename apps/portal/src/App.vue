<script lang="ts" setup>
import { computed, onMounted } from 'vue';

import { useMember } from './member/use-member';
import { useSite } from './site/use-site';
import { templateRegistry } from './templates/registry';

defineOptions({ name: 'PortalApp' });

const site = useSite();
const member = useMember();
const Layout = computed(() => templateRegistry[site.state.template].Layout);
/**
 * 站点数据就绪（或失败）前不渲染页面：模板在加载后才确定，若先按默认模板渲染再切换，
 * 整个页面会被重新挂载，会员授权回调等一次性流程会丢失状态。
 */
const ready = computed(() => site.state.loaded || Boolean(site.state.error));

onMounted(() => {
  void site.load();
  void member.load();
});
</script>

<template>
  <component :is="Layout" v-if="ready">
    <RouterView />
  </component>
  <div v-else aria-busy="true" class="portal-loading"></div>
</template>

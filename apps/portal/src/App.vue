<script lang="ts" setup>
import { computed, onBeforeUnmount, onMounted } from 'vue';

import { copy } from './copy';
import { memberBrowser } from './member/browser-session';
import { useMember } from './member/use-member';
import { tenantInMaintenance } from './site/maintenance-notice';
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

const stopSessionSync = memberBrowser.sync(() => window.location.reload());
onBeforeUnmount(stopSessionSync);

onMounted(() => {
  void site.load();
  void member.load();
});
</script>

<template>
  <div
    v-if="tenantInMaintenance"
    class="portal-maintenance-notice"
    data-test="portal-maintenance-notice"
    role="status"
  >
    {{ copy.maintenanceNotice }}
  </div>
  <component :is="Layout" v-if="ready">
    <RouterView />
  </component>
  <div v-else aria-busy="true" class="portal-loading"></div>
</template>

<style scoped>
/* 租户维护期间的提示条：在页面最上方，不挡住页面内容。 */
.portal-maintenance-notice {
  padding: 8px 16px;
  font-size: 14px;
  line-height: 1.5;
  color: #7a4b00;
  text-align: center;
  background: #fff4d6;
  border-bottom: 1px solid #f1d58a;
}
</style>

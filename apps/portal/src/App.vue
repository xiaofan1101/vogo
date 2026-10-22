<script lang="ts" setup>
import { computed, onMounted } from 'vue';

import { copy } from './copy';
import { useMember } from './member/use-member';
import { footerView, navItems } from './site/content';
import { useSite } from './site/use-site';

defineOptions({ name: 'PortalApp' });

const site = useSite();
const member = useMember();
const nav = computed(() =>
  navItems({
    adminEntry: Boolean(site.state.site?.adminEntryEnabled),
    hasArticles: site.state.articles.length > 0,
    hasDocs: site.state.hasDocs,
    memberMenus: [...member.state.menus],
    sections: site.state.sections,
  }),
);
const footer = computed(() =>
  footerView(site.state.sections.footer, site.siteName(), new Date().getFullYear()),
);

onMounted(() => {
  void site.load();
  void member.load();
});
</script>

<template>
  <div class="portal-shell" :style="{ '--brand': site.state.brandColor }">
    <header class="shell-header">
      <RouterLink class="shell-brand" to="/">{{ site.siteName() }}</RouterLink>
      <nav class="shell-nav">
        <template v-for="item in nav" :key="item.key">
          <a v-if="item.external" :href="item.to" rel="noopener noreferrer">{{ item.label }}</a>
          <RouterLink v-else :to="item.to">{{ item.label }}</RouterLink>
        </template>
      </nav>
      <RouterLink class="primary-btn" to="/member">
        {{ member.state.profile?.nickname || member.state.profile?.username || copy.login }}
      </RouterLink>
    </header>
    <RouterView />
    <footer class="shell-footer">{{ footer.copyright }}</footer>
  </div>
</template>

<style scoped>
.portal-shell {
  min-height: 100vh;
  background: var(--surface-muted);
}

.shell-header {
  display: flex;
  gap: 24px;
  align-items: center;
  justify-content: space-between;
  padding: 14px min(6vw, 72px);
  background: var(--surface);
  border-bottom: 1px solid var(--border);
}

.shell-brand {
  font-weight: 700;
}

.shell-nav {
  display: flex;
  flex-wrap: wrap;
  gap: 20px;
  color: var(--text-muted);
}

.shell-footer {
  padding: 24px min(6vw, 72px);
  color: var(--text-muted);
  border-top: 1px solid var(--border);
}
</style>

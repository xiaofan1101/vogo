<script lang="ts" setup>
import { computed, onBeforeUnmount, onMounted, ref } from 'vue';
import { useRoute } from 'vue-router';

import SiteIcon from '../../components/SiteIcon';
import SiteLink from '../../components/SiteLink.vue';
import { copy } from '../../copy';
import { useAppearance } from '../../site/use-appearance';
import { useSite } from '../../site/use-site';
import { useLayout } from '../use-layout';

import './theme.css';

defineOptions({ name: 'CleanLayout' });

const { brandColor, footer, initial, logo, memberAvatar, memberLabel, menuOpen, nav, siteName } =
  useLayout();
const { appearance, init, toggle } = useAppearance();
init();

const route = useRoute();
const site = useSite();
const atTop = ref(true);
/** 首页停在顶部时页头透明，叠在深色首屏上；往下滚、打开菜单或首屏没有渲染时恢复底色。 */
const overHero = computed(
  () => route.name === 'home' && site.state.loaded && atTop.value && !menuOpen.value,
);

/** 文章、文档的详情页也算在各自的栏目里；页内锚点不算页面。 */
function isActive(to: string) {
  if (to.includes('#')) return false;
  return to === '/' ? route.path === '/' : `${route.path}/`.startsWith(`${to}/`);
}

function updateAtTop() {
  atTop.value = window.scrollY <= 0;
}

onMounted(() => {
  updateAtTop();
  window.addEventListener('scroll', updateAtTop, { passive: true });
});
onBeforeUnmount(() => window.removeEventListener('scroll', updateAtTop));
</script>

<template>
  <div class="tpl tpl-clean" :style="{ '--brand': brandColor }">
    <header class="tc-header" :class="{ 'is-over': overHero }">
      <div class="tc-header-inner">
        <RouterLink class="tc-logo" to="/">
          <img v-if="logo" alt="" :src="logo" />
          <i v-else>{{ initial }}</i>
          <span>{{ siteName }}</span>
        </RouterLink>
        <nav class="tc-nav" :class="{ 'is-open': menuOpen }" @click="menuOpen = false">
          <SiteLink
            v-for="item in nav"
            :key="item.key"
            :class="{ 'is-active': isActive(item.to) }"
            :external="item.external"
            :to="item.to"
          >
            {{ item.label }}
          </SiteLink>
        </nav>
        <div class="tc-header-actions">
          <button
            :aria-label="appearance === 'dark' ? copy.themeLight : copy.themeDark"
            class="tc-icon-btn"
            :title="appearance === 'dark' ? copy.themeLight : copy.themeDark"
            type="button"
            @click="toggle"
          >
            <SiteIcon :name="appearance === 'dark' ? 'sun' : 'moon'" />
          </button>
          <SiteLink class="tc-account" to="/member">
            <img v-if="memberAvatar" alt="" :src="memberAvatar" />
            <SiteIcon v-else name="user" />
            <span>{{ memberLabel }}</span>
          </SiteLink>
          <button
            :aria-expanded="menuOpen"
            :aria-label="copy.menu"
            class="tc-icon-btn tc-menu"
            type="button"
            @click="menuOpen = !menuOpen"
          >
            <SiteIcon :name="menuOpen ? 'x' : 'menu'" />
          </button>
        </div>
      </div>
    </header>
    <main><slot></slot></main>
    <footer class="tc-footer" data-section="footer">
      <div class="tc-container">
        <div v-if="footer.summary || footer.columns.length" class="tc-footer-main">
          <div class="tc-footer-brand">
            <div class="tc-logo">
              <img v-if="logo" alt="" :src="logo" />
              <i v-else>{{ initial }}</i>
              <span>{{ siteName }}</span>
            </div>
            <p v-if="footer.summary">{{ footer.summary }}</p>
          </div>
          <div v-for="column in footer.columns" :key="column.title" class="tc-footer-column">
            <h4>{{ column.title }}</h4>
            <SiteLink v-for="link in column.links" :key="link.url" :to="link.url">
              {{ link.text }}
            </SiteLink>
          </div>
        </div>
        <div class="tc-footer-bottom">
          <div>
            <span>{{ footer.copyright }}</span>
            <a v-if="footer.icp" href="https://beian.miit.gov.cn/" rel="noopener" target="_blank">
              {{ footer.icp }}
            </a>
            <a v-if="footer.servicePhone" :href="`tel:${footer.servicePhone}`">
              {{ copy.servicePhone }} {{ footer.servicePhone }}
            </a>
            <a v-if="footer.serviceEmail" :href="`mailto:${footer.serviceEmail}`">
              {{ copy.serviceEmail }} {{ footer.serviceEmail }}
            </a>
          </div>
          <div>
            <RouterLink to="/legal/terms">{{ copy.userAgreement }}</RouterLink>
            <RouterLink to="/legal/privacy">{{ copy.privacyPolicy }}</RouterLink>
          </div>
        </div>
      </div>
    </footer>
  </div>
</template>

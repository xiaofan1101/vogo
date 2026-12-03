<script lang="ts" setup>
import SiteIcon from '../../components/SiteIcon';
import SiteLink from '../../components/SiteLink.vue';
import { copy } from '../../copy';
import { useLayout } from '../use-layout';

import './theme.css';

defineOptions({ name: 'GradientLayout' });

const { brandColor, footer, initial, logo, memberLabel, menuOpen, nav, siteName } = useLayout();
</script>

<template>
  <div class="tpl tpl-gradient" :style="{ '--brand': brandColor }">
    <header class="tg-header">
      <div class="tg-container tg-header-inner">
        <RouterLink class="tg-logo" to="/">
          <img v-if="logo" alt="" :src="logo" />
          <i v-else>{{ initial }}</i>
          <span>{{ siteName }}</span>
        </RouterLink>
        <nav class="tg-nav" :class="[{ 'is-open': menuOpen }]" @click="menuOpen = false">
          <SiteLink v-for="item in nav" :key="item.key" :external="item.external" :to="item.to">
            {{ item.label }}
          </SiteLink>
        </nav>
        <div class="tg-header-actions">
          <SiteLink class="tg-btn tg-btn-primary" to="/member">{{ memberLabel }}</SiteLink>
          <button
            :aria-expanded="menuOpen"
            :aria-label="copy.menu"
            class="tg-menu"
            type="button"
            @click="menuOpen = !menuOpen"
          >
            <SiteIcon name="menu" />
          </button>
        </div>
      </div>
    </header>
    <main><slot></slot></main>
    <footer class="tg-footer" data-section="footer">
      <div class="tg-container">
        <div v-if="footer.summary || footer.columns.length" class="tg-footer-grid">
          <div>
            <div class="tg-logo tg-logo-invert">
              <img v-if="logo" alt="" :src="logo" />
              <i v-else>{{ initial }}</i>
              <span>{{ siteName }}</span>
            </div>
            <p v-if="footer.summary">{{ footer.summary }}</p>
          </div>
          <div v-for="column in footer.columns" :key="column.title">
            <h4>{{ column.title }}</h4>
            <SiteLink v-for="link in column.links" :key="link.url" :to="link.url">
              {{ link.text }}
            </SiteLink>
          </div>
        </div>
        <div class="tg-footer-bottom">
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
          <RouterLink to="/legal/terms">{{ copy.userAgreement }}</RouterLink>
          <RouterLink to="/legal/privacy">{{ copy.privacyPolicy }}</RouterLink>
        </div>
      </div>
    </footer>
  </div>
</template>

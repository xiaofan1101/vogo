<script lang="ts" setup>
import SiteIcon from '../../components/SiteIcon';
import SiteLink from '../../components/SiteLink.vue';
import { copy } from '../../copy';
import { useLayout } from '../use-layout';

import './theme.css';

defineOptions({ name: 'MidnightLayout' });

const { brandColor, footer, initial, logo, memberLabel, menuOpen, nav, siteName } = useLayout();
</script>

<template>
  <div class="tpl tpl-midnight" :style="{ '--brand': brandColor }">
    <header class="tm-header">
      <div class="tm-container tm-header-inner">
        <RouterLink class="tm-logo" to="/">
          <img v-if="logo" alt="" :src="logo" />
          <i v-else>{{ initial }}</i>
          <span>{{ siteName }}</span>
        </RouterLink>
        <nav class="tm-nav" :class="[{ 'is-open': menuOpen }]" @click="menuOpen = false">
          <SiteLink v-for="item in nav" :key="item.key" :external="item.external" :to="item.to">
            {{ item.label }}
          </SiteLink>
        </nav>
        <div class="tm-header-actions">
          <SiteLink class="tm-btn tm-btn-primary" to="/member">{{ memberLabel }}</SiteLink>
          <button
            :aria-expanded="menuOpen"
            :aria-label="copy.menu"
            class="tm-menu"
            type="button"
            @click="menuOpen = !menuOpen"
          >
            <SiteIcon name="menu" />
          </button>
        </div>
      </div>
    </header>
    <main><slot></slot></main>
    <footer class="tm-footer" data-section="footer">
      <div class="tm-container">
        <div v-if="footer.summary || footer.columns.length" class="tm-footer-grid">
          <div>
            <div class="tm-logo tm-logo-invert">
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
        <div class="tm-footer-bottom">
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

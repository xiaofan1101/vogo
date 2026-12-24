<script lang="ts" setup>
import { computed } from 'vue';

import BrandArt from '../../components/BrandArt.vue';
import ProductShot from '../../components/ProductShot.vue';
import SiteIcon from '../../components/SiteIcon';
import SiteLink from '../../components/SiteLink.vue';
import { copy } from '../../copy';
import { useHomeView } from '../../site/use-home';
import { formatLocalDate } from '../../time-text';
import { matrixColumns } from '../matrix';
import Showcase from './Showcase.vue';

defineOptions({ name: 'CleanHome' });

/** 首屏标题超过这个字数时改用小一号的字，避免长标题把产品图挤出首屏。 */
const LONG_TITLE_LENGTH = 24;

const view = useHomeView();
const isLongTitle = computed(() => view.value.hero.title.length > LONG_TITLE_LENGTH);
</script>

<template>
  <div class="tc-home">
    <div class="tc-opening">
      <div v-if="view.announcement" class="tc-announce" data-section="announcement">
        <SiteLink v-if="view.announcement.url" :to="view.announcement.url">
          {{ view.announcement.title }}<SiteIcon name="arrow-right" />
        </SiteLink>
        <span v-else>{{ view.announcement.title }}</span>
      </div>

      <section class="tc-hero" data-section="hero">
        <div class="tc-container tc-hero-grid">
          <div class="tc-hero-copy">
            <span v-if="view.hero.badge" class="tc-badge">{{ view.hero.badge }}</span>
            <h1 :class="{ 'is-long': isLongTitle }">{{ view.hero.title }}</h1>
            <p class="tc-lead">{{ view.hero.subtitle }}</p>
            <div class="tc-actions">
              <SiteLink class="tc-btn tc-btn-primary" :to="view.hero.primaryAction.url">
                {{ view.hero.primaryAction.text }}
              </SiteLink>
              <SiteLink class="tc-btn tc-btn-ghost" :to="view.hero.secondaryAction.url">
                {{ view.hero.secondaryAction.text }}
              </SiteLink>
            </div>
            <ul v-if="view.hero.highlights.length" class="tc-highlights">
              <li v-for="item in view.hero.highlights" :key="item">
                <SiteIcon name="check" />{{ item }}
              </li>
            </ul>
          </div>
          <div class="tc-hero-visual">
            <div class="tc-hero-stage">
              <ProductShot
                v-if="view.hero.image"
                :alt="view.hero.title"
                eager
                :src="view.hero.image"
              />
              <BrandArt v-else />
            </div>
          </div>
        </div>
      </section>
    </div>

    <section v-if="view.features" id="features" class="tc-section" data-section="features">
      <div class="tc-container">
        <div class="tc-heading">
          <h2>{{ view.features.title }}</h2>
          <p v-if="view.features.subtitle">{{ view.features.subtitle }}</p>
        </div>
        <div class="tc-matrix" :data-columns="matrixColumns(view.features.items.length)">
          <article v-for="item in view.features.items" :key="item.title">
            <span class="tc-tile"><SiteIcon :name="item.icon" /></span>
            <h3>{{ item.title }}</h3>
            <p v-if="item.description">{{ item.description }}</p>
            <ul v-if="item.points?.length" class="tc-points">
              <li v-for="point in item.points" :key="point">{{ point }}</li>
            </ul>
          </article>
        </div>
      </div>
    </section>

    <section v-if="view.showcase" class="tc-section" data-section="showcase">
      <div class="tc-container">
        <div v-if="view.showcase.title" class="tc-heading">
          <h2>{{ view.showcase.title }}</h2>
        </div>
        <Showcase :items="view.showcase.items" />
      </div>
    </section>

    <section v-if="view.pricing" id="pricing" class="tc-section" data-section="pricing">
      <div class="tc-container">
        <div class="tc-heading">
          <h2>{{ view.pricing.title }}</h2>
          <p v-if="view.pricing.subtitle">{{ view.pricing.subtitle }}</p>
        </div>
        <div class="tc-table-wrap">
          <table class="tc-table">
            <thead>
              <tr>
                <th></th>
                <th
                  v-for="plan in view.pricing.plans"
                  :key="plan.name"
                  :class="{ 'is-highlight': plan.highlighted }"
                >
                  {{ plan.name }}<small v-if="plan.note">{{ plan.note }}</small>
                </th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="row in view.pricing.rows" :key="row.label">
                <td>{{ row.label }}</td>
                <td
                  v-for="(value, index) in row.values"
                  :key="index"
                  :class="{ 'is-highlight': view.pricing.plans[index]?.highlighted }"
                >
                  <span v-if="value === 'yes'" class="tc-yes" :title="copy.supported">
                    <SiteIcon name="check" />
                  </span>
                  <span v-else-if="value === 'no'" class="tc-no" :title="copy.unsupported">
                    <SiteIcon name="minus" />
                  </span>
                  <span v-else>{{ value }}</span>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>
    </section>

    <section v-if="view.cases" id="cases" class="tc-section" data-section="cases">
      <div class="tc-container">
        <div class="tc-heading">
          <h2>{{ view.cases.title }}</h2>
          <p v-if="view.cases.subtitle">{{ view.cases.subtitle }}</p>
        </div>
        <div class="tc-matrix" :data-columns="matrixColumns(view.cases.items.length)">
          <article v-for="item in view.cases.items" :key="item.name">
            <img v-if="item.logo" alt="" class="tc-case-logo" :src="item.logo" />
            <h3>{{ item.name }}</h3>
            <p v-if="item.summary">{{ item.summary }}</p>
          </article>
        </div>
      </div>
    </section>

    <section v-if="view.news.length" class="tc-section" data-section="news">
      <div class="tc-container tc-aside-layout">
        <div class="tc-heading">
          <h2>{{ copy.latestNews }}</h2>
          <SiteLink class="tc-more" to="/news">
            {{ copy.viewAll }}<SiteIcon name="arrow-right" />
          </SiteLink>
        </div>
        <div class="tc-news">
          <SiteLink v-for="item in view.news" :key="item.id" :to="`/news/${item.slug}`">
            <time :datetime="item.publishedAt">{{ formatLocalDate(item.publishedAt) }}</time>
            <div>
              <h3>{{ item.title }}</h3>
              <p v-if="item.summary">{{ item.summary }}</p>
            </div>
            <img v-if="item.cover" alt="" loading="lazy" :src="item.cover" />
          </SiteLink>
        </div>
      </div>
    </section>

    <section v-if="view.cta" class="tc-cta" data-section="cta">
      <div class="tc-container">
        <div class="tc-cta-card">
          <h2>{{ view.cta.title }}</h2>
          <p v-if="view.cta.subtitle">{{ view.cta.subtitle }}</p>
          <div class="tc-actions">
            <SiteLink
              v-if="view.cta.primaryAction"
              class="tc-btn tc-btn-primary"
              :to="view.cta.primaryAction.url"
            >
              {{ view.cta.primaryAction.text }}
            </SiteLink>
            <SiteLink
              v-if="view.cta.secondaryAction"
              class="tc-btn tc-btn-ghost"
              :to="view.cta.secondaryAction.url"
            >
              {{ view.cta.secondaryAction.text }}
            </SiteLink>
          </div>
        </div>
      </div>
    </section>
  </div>
</template>

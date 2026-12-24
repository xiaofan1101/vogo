<script lang="ts" setup>
import { computed } from 'vue';

import BrandArt from '../../components/BrandArt.vue';
import ProductShot from '../../components/ProductShot.vue';
import SiteIcon from '../../components/SiteIcon';
import SiteLink from '../../components/SiteLink.vue';
import { copy } from '../../copy';
import { useHomeView } from '../../site/use-home';
import { formatLocalDate } from '../../time-text';
import { splitEmphasis } from '../emphasis';
import { matrixColumns } from '../matrix';

defineOptions({ name: 'GradientHome' });

const view = useHomeView();
const title = computed(() => splitEmphasis(view.value.hero.title));
const floats = computed(() => view.value.hero.highlights.slice(0, 2));
</script>

<template>
  <div class="tg-home">
    <div v-if="view.announcement" class="tg-announce" data-section="announcement">
      <SiteLink v-if="view.announcement.url" :to="view.announcement.url">
        {{ view.announcement.title }}<SiteIcon name="arrow-right" />
      </SiteLink>
      <span v-else>{{ view.announcement.title }}</span>
    </div>

    <section class="tg-hero" data-section="hero">
      <div class="tg-container tg-hero-inner">
        <span v-if="view.hero.badge" class="tg-badge">{{ view.hero.badge }}</span>
        <h1>
          {{ title[0] }}<em data-emphasis>{{ title[1] }}</em>
        </h1>
        <p class="tg-lead">{{ view.hero.subtitle }}</p>
        <div class="tg-actions">
          <SiteLink class="tg-btn tg-btn-primary tg-btn-lg" :to="view.hero.primaryAction.url">
            {{ view.hero.primaryAction.text }}
          </SiteLink>
          <SiteLink class="tg-btn tg-btn-line tg-btn-lg" :to="view.hero.secondaryAction.url">
            {{ view.hero.secondaryAction.text }}<SiteIcon name="arrow-right" />
          </SiteLink>
        </div>
        <div class="tg-stage">
          <div
            v-for="(item, index) in floats"
            :key="item"
            class="tg-float"
            :class="[`tg-float-${index + 1}`]"
          >
            <span class="tg-float-icon"><SiteIcon name="check" /></span>{{ item }}
          </div>
          <ProductShot v-if="view.hero.image" eager :alt="view.hero.title" :src="view.hero.image" />
          <div v-else class="tg-stage-art"><BrandArt /></div>
        </div>
      </div>
    </section>

    <section v-if="view.features" id="features" class="tg-dark" data-section="features">
      <div class="tg-container">
        <div class="tg-heading">
          <h2>{{ view.features.title }}</h2>
          <p v-if="view.features.subtitle">{{ view.features.subtitle }}</p>
        </div>
        <div class="tg-dark-grid" :data-columns="matrixColumns(view.features.items.length)">
          <article v-for="item in view.features.items" :key="item.title">
            <SiteIcon :name="item.icon" />
            <h3>{{ item.title }}</h3>
            <p v-if="item.description">{{ item.description }}</p>
            <ul v-if="item.points?.length">
              <li v-for="point in item.points" :key="point">{{ point }}</li>
            </ul>
          </article>
        </div>
      </div>
    </section>

    <section v-if="view.showcase" class="tg-section" data-section="showcase">
      <div class="tg-container">
        <div v-if="view.showcase.title" class="tg-heading">
          <h2>{{ view.showcase.title }}</h2>
        </div>
        <div
          v-for="(item, index) in view.showcase.items"
          :key="item.title"
          class="tg-split"
          :class="[{ 'is-reverse': index % 2 === 1 }]"
        >
          <div class="tg-split-visual">
            <ProductShot v-if="item.image" :alt="item.title" :src="item.image" />
            <BrandArt v-else :variant="index" />
          </div>
          <div>
            <span v-if="item.kicker" class="tg-kicker">{{ item.kicker }}</span>
            <h3>{{ item.title }}</h3>
            <p v-if="item.description" class="tg-desc">{{ item.description }}</p>
            <ul v-if="item.points?.length" class="tg-feat">
              <li v-for="point in item.points" :key="point.title">
                <span class="tg-feat-icon"><SiteIcon name="check" /></span>
                <div>
                  <b>{{ point.title }}</b
                  ><span v-if="point.text">{{ point.text }}</span>
                </div>
              </li>
            </ul>
            <SiteLink v-if="item.link" class="tg-more" :to="item.link.url">
              {{ item.link.text }}<SiteIcon name="arrow-right" />
            </SiteLink>
          </div>
        </div>
      </div>
    </section>

    <section v-if="view.pricing" id="pricing" class="tg-section" data-section="pricing">
      <div class="tg-container">
        <div class="tg-heading">
          <h2>{{ view.pricing.title }}</h2>
          <p v-if="view.pricing.subtitle">{{ view.pricing.subtitle }}</p>
        </div>
        <div class="tg-plans">
          <article
            v-for="(plan, planIndex) in view.pricing.plans"
            :key="plan.name"
            class="tg-plan"
            :class="[{ 'is-highlight': plan.highlighted }]"
          >
            <h3>{{ plan.name }}</h3>
            <p v-if="plan.note">{{ plan.note }}</p>
            <ul>
              <li v-for="row in view.pricing.rows" :key="row.label">
                <span>{{ row.label }}</span>
                <SiteIcon v-if="row.values[planIndex] === 'yes'" name="check" class="tg-yes" />
                <SiteIcon
                  v-else-if="row.values[planIndex] === 'no'"
                  :aria-label="copy.unsupported"
                  class="tg-no"
                  name="minus"
                />
                <b v-else>{{ row.values[planIndex] }}</b>
              </li>
            </ul>
          </article>
        </div>
      </div>
    </section>

    <section v-if="view.cases" id="cases" class="tg-section tg-soft" data-section="cases">
      <div class="tg-container">
        <div class="tg-heading">
          <h2>{{ view.cases.title }}</h2>
          <p v-if="view.cases.subtitle">{{ view.cases.subtitle }}</p>
        </div>
        <div class="tg-grid">
          <article v-for="item in view.cases.items" :key="item.name" class="tg-card">
            <img v-if="item.logo" alt="" class="tg-case-logo" :src="item.logo" />
            <h3>{{ item.name }}</h3>
            <p v-if="item.summary">{{ item.summary }}</p>
          </article>
        </div>
      </div>
    </section>

    <section v-if="view.news.length" class="tg-section" data-section="news">
      <div class="tg-container">
        <div class="tg-heading tg-heading-row">
          <h2>{{ copy.latestNews }}</h2>
          <SiteLink class="tg-more" to="/news">
            {{ copy.viewAll }}<SiteIcon name="arrow-right" />
          </SiteLink>
        </div>
        <div class="tg-grid">
          <SiteLink
            v-for="item in view.news"
            :key="item.id"
            class="tg-card tg-news"
            :to="`/news/${item.slug}`"
          >
            <small>{{ formatLocalDate(item.publishedAt) }}</small>
            <h3>{{ item.title }}</h3>
            <p v-if="item.summary">{{ item.summary }}</p>
          </SiteLink>
        </div>
      </div>
    </section>

    <section v-if="view.cta" class="tg-cta" data-section="cta">
      <div class="tg-container tg-cta-inner">
        <h2>{{ view.cta.title }}</h2>
        <p v-if="view.cta.subtitle">{{ view.cta.subtitle }}</p>
        <div class="tg-actions">
          <SiteLink
            v-if="view.cta.primaryAction"
            class="tg-btn tg-btn-white tg-btn-lg"
            :to="view.cta.primaryAction.url"
          >
            {{ view.cta.primaryAction.text }}
          </SiteLink>
          <SiteLink
            v-if="view.cta.secondaryAction"
            class="tg-btn tg-btn-ghost tg-btn-lg"
            :to="view.cta.secondaryAction.url"
          >
            {{ view.cta.secondaryAction.text }}
          </SiteLink>
        </div>
      </div>
    </section>
  </div>
</template>

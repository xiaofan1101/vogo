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

defineOptions({ name: 'MidnightHome' });

/** bento 拼贴中跨两列的功能卡序号（从 0 开始）。 */
const WIDE_FEATURES = new Set([0, 3]);

const BENTO_COLUMNS = 3;

const view = useHomeView();
/** 最后一张卡在三列布局里占的列数：补满最后一行，不留空格。 */
const lastFeatureSpan = computed(() => {
  const spans = (view.value.features?.items ?? []).map((_, index) =>
    WIDE_FEATURES.has(index) ? 2 : 1,
  );
  const total = spans.reduce((sum, span) => sum + span, 0);
  const missing = (BENTO_COLUMNS - (total % BENTO_COLUMNS)) % BENTO_COLUMNS;
  return (spans.at(-1) ?? 1) + missing;
});
const title = computed(() => splitEmphasis(view.value.hero.title));
</script>

<template>
  <div class="tm-home">
    <div v-if="view.announcement" class="tm-announce" data-section="announcement">
      <SiteLink v-if="view.announcement.url" :to="view.announcement.url">
        <i></i>{{ view.announcement.title }}<SiteIcon name="arrow-right" />
      </SiteLink>
      <span v-else><i></i>{{ view.announcement.title }}</span>
    </div>

    <section class="tm-hero" data-section="hero">
      <div class="tm-container tm-hero-inner">
        <span v-if="view.hero.badge" class="tm-pill"><i></i>{{ view.hero.badge }}</span>
        <h1>
          {{ title[0] }}<em data-emphasis>{{ title[1] }}</em>
        </h1>
        <p class="tm-lead">{{ view.hero.subtitle }}</p>
        <div class="tm-actions">
          <SiteLink class="tm-btn tm-btn-primary tm-btn-lg" :to="view.hero.primaryAction.url">
            {{ view.hero.primaryAction.text }}
          </SiteLink>
          <SiteLink class="tm-btn tm-btn-line tm-btn-lg" :to="view.hero.secondaryAction.url">
            {{ view.hero.secondaryAction.text }}
          </SiteLink>
        </div>
        <ul v-if="view.hero.highlights.length" class="tm-highlights">
          <li v-for="item in view.hero.highlights" :key="item">
            <SiteIcon name="check" />{{ item }}
          </li>
        </ul>
        <div class="tm-stage" :class="[{ 'has-shot': view.hero.image }]">
          <ProductShot v-if="view.hero.image" eager :alt="view.hero.title" :src="view.hero.image" />
          <div v-else class="tm-stage-art"><BrandArt /></div>
        </div>
      </div>
    </section>

    <section v-if="view.features" id="features" class="tm-section" data-section="features">
      <div class="tm-container">
        <div class="tm-head">
          <h2>{{ view.features.title }}</h2>
          <p v-if="view.features.subtitle">{{ view.features.subtitle }}</p>
        </div>
        <div class="tm-bento" :style="{ '--last-span': lastFeatureSpan }">
          <article
            v-for="(item, index) in view.features.items"
            :key="item.title"
            :data-span="WIDE_FEATURES.has(index) ? '2' : '1'"
          >
            <h3><SiteIcon :name="item.icon" />{{ item.title }}</h3>
            <p v-if="item.description">{{ item.description }}</p>
            <ul v-if="item.points?.length" class="tm-chips">
              <li v-for="point in item.points" :key="point">{{ point }}</li>
            </ul>
          </article>
        </div>
      </div>
    </section>

    <section v-if="view.showcase" class="tm-section" data-section="showcase">
      <div class="tm-container">
        <div v-if="view.showcase.title" class="tm-head">
          <h2>{{ view.showcase.title }}</h2>
        </div>
        <div
          v-for="(item, index) in view.showcase.items"
          :key="item.title"
          class="tm-split"
          :class="[{ 'is-reverse': index % 2 === 1 }]"
        >
          <div class="tm-split-visual">
            <ProductShot v-if="item.image" :alt="item.title" :src="item.image" />
            <BrandArt v-else :variant="index" />
          </div>
          <div>
            <span v-if="item.kicker" class="tm-kicker">{{ item.kicker }}</span>
            <h3>{{ item.title }}</h3>
            <p v-if="item.description" class="tm-desc">{{ item.description }}</p>
            <ul v-if="item.points?.length" class="tm-points">
              <li v-for="point in item.points" :key="point.title">
                <SiteIcon name="check" />
                <div>
                  <b>{{ point.title }}</b
                  ><span v-if="point.text">{{ point.text }}</span>
                </div>
              </li>
            </ul>
            <SiteLink v-if="item.link" class="tm-more" :to="item.link.url">
              {{ item.link.text }}<SiteIcon name="arrow-right" />
            </SiteLink>
          </div>
        </div>
      </div>
    </section>

    <section v-if="view.pricing" id="pricing" class="tm-section" data-section="pricing">
      <div class="tm-container">
        <div class="tm-head">
          <h2>{{ view.pricing.title }}</h2>
          <p v-if="view.pricing.subtitle">{{ view.pricing.subtitle }}</p>
        </div>
        <div class="tm-table-wrap">
          <table class="tm-table">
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
                  <span v-if="value === 'yes'" class="tm-yes" :title="copy.supported">
                    <SiteIcon name="check" />
                  </span>
                  <span v-else-if="value === 'no'" class="tm-no" :title="copy.unsupported">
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

    <section v-if="view.cases" id="cases" class="tm-section" data-section="cases">
      <div class="tm-container">
        <div class="tm-head">
          <h2>{{ view.cases.title }}</h2>
          <p v-if="view.cases.subtitle">{{ view.cases.subtitle }}</p>
        </div>
        <div class="tm-grid">
          <article v-for="item in view.cases.items" :key="item.name" class="tm-card">
            <img v-if="item.logo" alt="" class="tm-case-logo" :src="item.logo" />
            <h3>{{ item.name }}</h3>
            <p v-if="item.summary">{{ item.summary }}</p>
          </article>
        </div>
      </div>
    </section>

    <section v-if="view.news.length" class="tm-section" data-section="news">
      <div class="tm-container">
        <div class="tm-head tm-head-row">
          <h2>{{ copy.latestNews }}</h2>
          <SiteLink class="tm-more" to="/news">
            {{ copy.viewAll }}<SiteIcon name="arrow-right" />
          </SiteLink>
        </div>
        <div class="tm-grid">
          <SiteLink
            v-for="item in view.news"
            :key="item.id"
            class="tm-card tm-news"
            :to="`/news/${item.slug}`"
          >
            <small>{{ formatLocalDate(item.publishedAt) }}</small>
            <h3>{{ item.title }}</h3>
            <p v-if="item.summary">{{ item.summary }}</p>
          </SiteLink>
        </div>
      </div>
    </section>

    <section v-if="view.cta" class="tm-cta" data-section="cta">
      <div class="tm-container">
        <h2>{{ view.cta.title }}</h2>
        <p v-if="view.cta.subtitle">{{ view.cta.subtitle }}</p>
        <div class="tm-actions">
          <SiteLink
            v-if="view.cta.primaryAction"
            class="tm-btn tm-btn-primary tm-btn-lg"
            :to="view.cta.primaryAction.url"
          >
            {{ view.cta.primaryAction.text }}
          </SiteLink>
          <SiteLink
            v-if="view.cta.secondaryAction"
            class="tm-btn tm-btn-line tm-btn-lg"
            :to="view.cta.secondaryAction.url"
          >
            {{ view.cta.secondaryAction.text }}
          </SiteLink>
        </div>
      </div>
    </section>
  </div>
</template>

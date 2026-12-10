<script lang="ts" setup>
import BrandArt from '../../components/BrandArt.vue';
import ProductShot from '../../components/ProductShot.vue';
import SiteIcon from '../../components/SiteIcon';
import SiteLink from '../../components/SiteLink.vue';
import { copy } from '../../copy';
import { useHomeView } from '../../site/use-home';
import { formatLocalDate } from '../../time-text';

defineOptions({ name: 'CleanHome' });

const view = useHomeView();
</script>

<template>
  <div class="tc-home">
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
          <h1>{{ view.hero.title }}</h1>
          <p class="tc-lead">{{ view.hero.subtitle }}</p>
          <div class="tc-actions">
            <SiteLink class="tc-btn tc-btn-primary tc-btn-lg" :to="view.hero.primaryAction.url">
              {{ view.hero.primaryAction.text }}
            </SiteLink>
            <SiteLink class="tc-btn tc-btn-line tc-btn-lg" :to="view.hero.secondaryAction.url">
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
          <ProductShot v-if="view.hero.image" :alt="view.hero.title" :src="view.hero.image" />
          <BrandArt v-else />
        </div>
      </div>
    </section>

    <section v-if="view.features" id="features" class="tc-section tc-muted" data-section="features">
      <div class="tc-container">
        <div class="tc-heading">
          <h2>{{ view.features.title }}</h2>
          <p v-if="view.features.subtitle">{{ view.features.subtitle }}</p>
        </div>
        <div class="tc-feature-grid">
          <article v-for="item in view.features.items" :key="item.title" class="tc-card">
            <span class="tc-icon"><SiteIcon :name="item.icon" /></span>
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
        <div
          v-for="(item, index) in view.showcase.items"
          :key="item.title"
          class="tc-showcase"
          :class="[{ 'is-reverse': index % 2 === 1 }]"
        >
          <div class="tc-showcase-copy">
            <span v-if="item.kicker" class="tc-kicker">{{ item.kicker }}</span>
            <h3>{{ item.title }}</h3>
            <p v-if="item.description">{{ item.description }}</p>
            <ul v-if="item.points?.length" class="tc-showcase-points">
              <li v-for="point in item.points" :key="point.title">
                <SiteIcon name="check" />
                <div>
                  <b>{{ point.title }}</b
                  ><span v-if="point.text">{{ point.text }}</span>
                </div>
              </li>
            </ul>
            <SiteLink v-if="item.link" class="tc-more" :to="item.link.url">
              {{ item.link.text }}<SiteIcon name="arrow-right" />
            </SiteLink>
          </div>
          <div class="tc-showcase-visual">
            <ProductShot v-if="item.image" :alt="item.title" :src="item.image" />
            <BrandArt v-else />
          </div>
        </div>
      </div>
    </section>

    <section v-if="view.pricing" id="pricing" class="tc-section tc-muted" data-section="pricing">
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
        <div class="tc-case-grid">
          <article v-for="item in view.cases.items" :key="item.name" class="tc-card">
            <img v-if="item.logo" alt="" class="tc-case-logo" :src="item.logo" />
            <h3>{{ item.name }}</h3>
            <p v-if="item.summary">{{ item.summary }}</p>
          </article>
        </div>
      </div>
    </section>

    <section v-if="view.news.length" class="tc-section tc-muted" data-section="news">
      <div class="tc-container">
        <div class="tc-heading tc-heading-row">
          <h2>{{ copy.latestNews }}</h2>
          <SiteLink class="tc-more" to="/news">
            {{ copy.viewAll }}<SiteIcon name="arrow-right" />
          </SiteLink>
        </div>
        <div class="tc-news-grid">
          <SiteLink
            v-for="item in view.news"
            :key="item.id"
            class="tc-card tc-news"
            :to="`/news/${item.slug}`"
          >
            <small>{{ formatLocalDate(item.publishedAt) }}</small>
            <h3>{{ item.title }}</h3>
            <p v-if="item.summary">{{ item.summary }}</p>
          </SiteLink>
        </div>
      </div>
    </section>

    <section v-if="view.cta" class="tc-cta" data-section="cta">
      <div class="tc-container tc-cta-inner">
        <div>
          <h2>{{ view.cta.title }}</h2>
          <p v-if="view.cta.subtitle">{{ view.cta.subtitle }}</p>
        </div>
        <div class="tc-actions">
          <SiteLink
            v-if="view.cta.primaryAction"
            class="tc-btn tc-btn-primary tc-btn-lg"
            :to="view.cta.primaryAction.url"
          >
            {{ view.cta.primaryAction.text }}
          </SiteLink>
          <SiteLink
            v-if="view.cta.secondaryAction"
            class="tc-btn tc-btn-line tc-btn-lg"
            :to="view.cta.secondaryAction.url"
          >
            {{ view.cta.secondaryAction.text }}
          </SiteLink>
        </div>
      </div>
    </section>
  </div>
</template>

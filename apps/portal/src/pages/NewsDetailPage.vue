<script lang="ts" setup>
import type { ArticleDetail } from '../api';

import { computed, ref, watch } from 'vue';
import { useRoute } from 'vue-router';

import { renderSafeMarkdown } from '../../../../packages/utils/src/safe-markdown';
import { getArticleDetailApi } from '../api';
import { copy } from '../copy';

defineOptions({ name: 'PortalNewsDetailPage' });

const route = useRoute();
const article = ref<ArticleDetail>();
const missing = ref(false);
const html = computed(() => renderSafeMarkdown(article.value?.content || ''));

watch(
  () => route.params.slug,
  async (slug) => {
    article.value = undefined;
    missing.value = false;
    try {
      article.value = (await getArticleDetailApi(String(slug))).item;
    } catch {
      missing.value = true;
    }
  },
  { immediate: true },
);
</script>

<template>
  <section class="page">
    <RouterLink class="secondary-btn" to="/news">← {{ copy.backToList }}</RouterLink>
    <article v-if="article" class="news-detail markdown-body">
      <small>{{ article.publishedAt?.slice(0, 10) }}</small>
      <h1>{{ article.title }}</h1>
      <p v-if="article.summary" class="document-summary">{{ article.summary }}</p>
      <div v-html="html"></div>
    </article>
    <p v-else-if="missing" class="empty-state">{{ copy.noData }}</p>
  </section>
</template>

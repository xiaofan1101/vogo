<script lang="ts" setup>
import type { ArticleDetail } from '../api';

import { computed, ref, watch } from 'vue';
import { useRoute } from 'vue-router';

import { renderSafeMarkdown } from '../../../../packages/utils/src/safe-markdown';
import { getArticleDetailApi, isNotFoundError } from '../api';
import NotFoundView from '../components/NotFoundView.vue';
import { copy } from '../copy';
import { notFoundPage, usePageMeta } from '../site/page-meta';
import { formatLocalDate } from '../time-text';

defineOptions({ name: 'PortalNewsDetailPage' });

const route = useRoute();
const article = ref<ArticleDetail>();
/** 文章不存在（未发布、已删除或别名错误）：显示 404 视图。 */
const missing = ref(false);
/** 网络或服务故障：提示请求失败，不当作文章不存在。 */
const failed = ref(false);
const html = computed(() => renderSafeMarkdown(article.value?.content || ''));

usePageMeta(() => {
  if (missing.value) return notFoundPage();
  const item = article.value;
  return {
    description: item?.seoDescription || item?.summary,
    name: item ? item.seoTitle || item.title : copy.latestNews,
  };
});

watch(
  () => route.params.slug,
  async (slug) => {
    article.value = undefined;
    missing.value = false;
    failed.value = false;
    try {
      const item = (await getArticleDetailApi(String(slug))).item;
      // 快速切换文章时只显示当前地址对应的那一篇。
      if (route.params.slug === slug) article.value = item;
    } catch (error) {
      if (route.params.slug !== slug) return;
      missing.value = isNotFoundError(error);
      failed.value = !missing.value;
    }
  },
  { immediate: true },
);
</script>

<template>
  <NotFoundView v-if="missing" />
  <section v-else class="page">
    <RouterLink class="secondary-btn" to="/news">← {{ copy.backToList }}</RouterLink>
    <article v-if="article" class="news-detail markdown-body">
      <small>{{ formatLocalDate(article.publishedAt) }}</small>
      <h1>{{ article.title }}</h1>
      <p v-if="article.summary" class="document-summary">{{ article.summary }}</p>
      <div v-html="html"></div>
    </article>
    <p v-else-if="failed" class="empty-state" role="alert">{{ copy.requestFailed }}</p>
  </section>
</template>

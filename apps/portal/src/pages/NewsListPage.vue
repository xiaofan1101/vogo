<script lang="ts" setup>
import type { ArticleItem } from '../api';

import { computed, onMounted, ref } from 'vue';

import { getArticleListApi } from '../api';
import { copy } from '../copy';
import { usePageMeta } from '../site/page-meta';
import { formatLocalDate } from '../time-text';

defineOptions({ name: 'PortalNewsListPage' });

usePageMeta(() => ({ name: copy.latestNews }));

const PAGE_SIZE = 12;

const items = ref<ArticleItem[]>([]);
const total = ref(0);
const page = ref(1);
const loading = ref(false);
const pageCount = computed(() => Math.max(1, Math.ceil(total.value / PAGE_SIZE)));

async function load(target: number) {
  loading.value = true;
  try {
    const data = await getArticleListApi(target, PAGE_SIZE);
    items.value = data.items;
    total.value = data.total;
    page.value = target;
  } finally {
    loading.value = false;
  }
}

onMounted(() => load(1));
</script>

<template>
  <section class="page" :aria-busy="loading">
    <div class="page-heading">
      <h1>{{ copy.latestNews }}</h1>
    </div>
    <div v-if="items.length" class="news-list">
      <RouterLink v-for="item in items" :key="item.id" class="news-card" :to="`/news/${item.slug}`">
        <small>{{ formatLocalDate(item.publishedAt) }}</small>
        <h3>{{ item.title }}</h3>
        <p>{{ item.summary }}</p>
      </RouterLink>
    </div>
    <p v-else-if="!loading" class="empty-state">{{ copy.noArticles }}</p>
    <div v-if="pageCount > 1" class="pager">
      <button class="secondary-btn" :disabled="page <= 1" type="button" @click="load(page - 1)">
        ←
      </button>
      <span>{{ page }} / {{ pageCount }}</span>
      <button
        class="secondary-btn"
        :disabled="page >= pageCount"
        type="button"
        @click="load(page + 1)"
      >
        →
      </button>
    </div>
  </section>
</template>

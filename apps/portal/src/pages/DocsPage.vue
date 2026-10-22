<script lang="ts" setup>
import type { DocumentCategoryItem, DocumentItem } from '../api';

import { computed, onMounted, ref, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';

import { renderSafeMarkdown } from '../../../../packages/utils/src/safe-markdown';
import { getDocumentDetailApi, getDocumentTreeApi, searchDocumentsApi } from '../api';
import { copy } from '../copy';

defineOptions({ name: 'PortalDocsPage' });

const route = useRoute();
const router = useRouter();
const categories = ref<DocumentCategoryItem[]>([]);
const documents = ref<DocumentItem[]>([]);
const selected = ref<DocumentItem>();
const categoryId = ref('');
const keyword = ref('');
const html = computed(() => renderSafeMarkdown(selected.value?.content || ''));
const visibleDocuments = computed(() =>
  categoryId.value
    ? documents.value.filter((item) => item.categoryId === categoryId.value)
    : documents.value,
);

async function loadTree() {
  const data = await getDocumentTreeApi();
  categories.value = data.categories;
  documents.value = data.documents;
}

async function showDocument(slug: string | undefined) {
  const target = slug || documents.value[0]?.slug;
  selected.value = target ? (await getDocumentDetailApi(target)).item : undefined;
}

function openDocument(item: DocumentItem) {
  void router.push(`/docs/${item.slug}`);
}

async function search() {
  const value = keyword.value.trim();
  categoryId.value = '';
  if (!value) {
    await loadTree();
    return;
  }
  documents.value = (await searchDocumentsApi(value)).items;
}

watch(
  () => route.params.slug,
  (slug) => showDocument(slug ? String(slug) : undefined),
);

onMounted(async () => {
  await loadTree();
  await showDocument(route.params.slug ? String(route.params.slug) : undefined);
});
</script>

<template>
  <section class="page docs-section">
    <div class="section-heading">
      <div class="page-heading">
        <h1>{{ copy.docs }}</h1>
        <p>{{ copy.docsHint }}</p>
      </div>
      <div class="search-box">
        <input v-model="keyword" :placeholder="copy.searchDocs" @keyup.enter="search" />
        <button class="primary-btn" type="button" @click="search">{{ copy.search }}</button>
      </div>
    </div>
    <div class="docs-layout">
      <aside class="docs-sidebar">
        <button :class="{ active: !categoryId }" type="button" @click="categoryId = ''">
          {{ copy.allDocuments }}
        </button>
        <button
          v-for="category in categories"
          :key="category.id"
          :class="{ active: categoryId === category.id }"
          type="button"
          @click="categoryId = category.id"
        >
          {{ category.name }}
        </button>
      </aside>
      <div class="docs-list">
        <button
          v-for="item in visibleDocuments"
          :key="item.id"
          :class="{ active: selected?.id === item.id }"
          type="button"
          @click="openDocument(item)"
        >
          <strong>{{ item.title }}</strong><span>{{ item.summary }}</span>
        </button>
        <p v-if="visibleDocuments.length === 0">{{ copy.docsEmpty }}</p>
      </div>
      <article v-if="selected" class="markdown-body">
        <p class="eyebrow">{{ selected.categoryName }}</p>
        <h2>{{ selected.title }}</h2>
        <p class="document-summary">{{ selected.summary }}</p>
        <div v-html="html"></div>
      </article>
    </div>
  </section>
</template>

<script lang="ts" setup>
import type { DocumentCategoryItem, DocumentItem, DocumentSummaryItem } from '../api';

import { computed, onMounted, ref, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';

import { renderSafeMarkdown } from '../../../../packages/utils/src/safe-markdown';
import { getDocumentDetailApi, isNotFoundError } from '../api';
import NotFoundView from '../components/NotFoundView.vue';
import { copy } from '../copy';
import { useCategoryTree } from '../docs/use-category-tree';
import { useDocumentCatalog } from '../docs/use-document-catalog';
import { notFoundPage, usePageMeta } from '../site/page-meta';

defineOptions({ name: 'PortalDocsPage' });

const route = useRoute();
const router = useRouter();
const tree = useCategoryTree();
const catalog = useDocumentCatalog();
const { rows, loading: treeLoading } = tree;
const { categoryId, documents, hasMore, loading, searching } = catalog;
const selected = ref<DocumentItem>();
/** 地址里的文档不存在（未发布、所在分类自己或上级停用、别名错误）：显示 404 视图。 */
const missing = ref(false);
const keyword = ref('');
const html = computed(() => renderSafeMarkdown(selected.value?.content || ''));

usePageMeta(() => {
  if (missing.value) return notFoundPage();
  const item = selected.value;
  return {
    description: item?.seoDescription || item?.summary,
    name: item ? item.seoTitle || item.title : copy.docs,
  };
});

/** 地址里没有指定文档：选中默认分类（已选过的保留），打开它的第一篇。 */
async function openDefaultDocument() {
  if (!searching.value && !categoryId.value) {
    const id = await tree.defaultCategory();
    if (id) await catalog.selectCategory(id);
  }
  const first = documents.value[0];
  if (!first) {
    selected.value = undefined;
    return;
  }
  const detail = await getDocumentDetailApi(first.slug);
  selected.value = detail.item;
}

/** 按别名打开文档：左栏逐层展开到文档所在的分类，中间一栏换成这个分类的文档（搜索时不动），当前文档才能高亮。 */
async function openDocument(slug: string) {
  const { categoryPath, item } = await getDocumentDetailApi(slug);
  selected.value = item;
  await tree.reveal(categoryPath);
  if (!searching.value && categoryId.value !== item.categoryId) {
    await catalog.selectCategory(item.categoryId);
  }
}

async function showDocument(slug: string | undefined) {
  missing.value = false;
  try {
    await (slug ? openDocument(slug) : openDefaultDocument());
  } catch (error) {
    selected.value = undefined;
    // 只有地址里指定的文档不存在才是 404；默认打开的第一篇读取失败不影响文档列表。
    if (!slug || !isNotFoundError(error)) throw error;
    missing.value = true;
  }
}

function goToDocument(item: DocumentSummaryItem) {
  void router.push(`/docs/${item.slug}`);
}

/** 点一个分类：选中它、列出它的文档；有子分类时展开，已选中又展开着时再点收起。 */
function openCategory(category: DocumentCategoryItem) {
  const wasSelected = !searching.value && categoryId.value === category.id;
  keyword.value = '';
  void catalog.selectCategory(category.id);
  if (!category.hasChildren) return;
  void (wasSelected ? tree.toggle(category.id) : tree.expand(category.id));
}

function search() {
  void catalog.searchDocuments(keyword.value);
}

watch(
  () => route.params.slug,
  (slug) => showDocument(slug ? String(slug) : undefined),
);

onMounted(async () => {
  await tree.loadRoot();
  await showDocument(route.params.slug ? String(route.params.slug) : undefined);
});
</script>

<template>
  <NotFoundView v-if="missing" />
  <section v-else class="page docs-section">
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
      <aside class="docs-sidebar" :aria-busy="treeLoading">
        <template
          v-for="row in rows"
          :key="row.kind === 'category' ? `c${row.category.id}` : `m${row.pid}`"
        >
          <button
            v-if="row.kind === 'category'"
            :aria-expanded="row.category.hasChildren ? row.expanded : undefined"
            :class="{ active: !searching && categoryId === row.category.id }"
            :style="{ '--depth': row.depth }"
            type="button"
            @click="openCategory(row.category)"
          >
            <span class="docs-category">
              <i
                :class="{
                  'docs-toggle': row.category.hasChildren,
                  expanded: row.expanded,
                }"
                aria-hidden="true"
              ></i>
              <span>{{ row.category.name }}</span>
            </span>
            <small>{{ row.category.documentCount }}</small>
          </button>
          <button
            v-else
            class="docs-more"
            :disabled="treeLoading"
            :style="{ '--depth': row.depth }"
            type="button"
            @click="tree.loadLevel(row.pid)"
          >
            {{ copy.loadMore }}
          </button>
        </template>
      </aside>
      <div class="docs-list" :aria-busy="loading">
        <button
          v-for="item in documents"
          :key="item.id"
          :class="{ active: selected?.id === item.id }"
          type="button"
          @click="goToDocument(item)"
        >
          <strong>{{ item.title }}</strong
          ><span>{{ item.summary }}</span>
        </button>
        <p v-if="documents.length === 0 && !loading">{{ copy.docsEmpty }}</p>
        <button
          v-if="hasMore"
          class="docs-more"
          :disabled="loading"
          type="button"
          @click="catalog.loadMore()"
        >
          {{ loading ? copy.process : copy.loadMore }}
        </button>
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

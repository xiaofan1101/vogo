<script lang="ts" setup>
import type { DocumentCategoryItem, DocumentItem, DocumentSummaryItem } from '../api';

import { onMounted, ref, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';

import { getDocumentDetailApi, isNotFoundError } from '../api';
import NotFoundView from '../components/NotFoundView.vue';
import SafeMarkdown from '../components/SafeMarkdown.vue';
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
/** 读文档失败（5xx、网络断开）：正文区显示「请求失败」，不留一片空白。 */
const failed = ref(false);
const keyword = ref('');
/** 每次打开文档的序号：连点两篇时，先发出、后返回的那篇不能覆盖当前地址的文档。 */
let showVersion = 0;

usePageMeta(() => {
  if (missing.value) return notFoundPage();
  const item = selected.value;
  return {
    description: item?.seoDescription || item?.summary,
    name: item ? item.seoTitle || item.title : copy.docs,
  };
});

/** 地址里没有指定文档：选中默认分类（已选过的保留），打开它的第一篇。 */
async function openDefaultDocument(isCurrent: () => boolean) {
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
  if (isCurrent()) selected.value = detail.item;
}

/** 按别名打开文档：左栏逐层展开到文档所在的分类，中间一栏换成这个分类的文档（搜索时不动），当前文档才能高亮。 */
async function openDocument(slug: string, isCurrent: () => boolean) {
  const { categoryPath, item } = await getDocumentDetailApi(slug);
  if (!isCurrent()) return;
  selected.value = item;
  await tree.reveal(categoryPath);
  if (!searching.value && categoryId.value !== item.categoryId) {
    await catalog.selectCategory(item.categoryId);
  }
}

async function showDocument(slug: string | undefined) {
  const version = ++showVersion;
  const isCurrent = () => version === showVersion;
  missing.value = false;
  failed.value = false;
  try {
    await (slug ? openDocument(slug, isCurrent) : openDefaultDocument(isCurrent));
  } catch (error) {
    if (!isCurrent()) return;
    selected.value = undefined;
    // 只有地址里指定的文档不存在才是 404；其他错误在正文区提示请求失败，文档列表照常可用。
    if (slug && isNotFoundError(error)) {
      missing.value = true;
      return;
    }
    failed.value = true;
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
      <p v-if="failed" class="empty-state" role="alert">{{ copy.requestFailed }}</p>
      <SafeMarkdown v-else-if="selected" :content="selected.content">
        <p class="eyebrow">{{ selected.categoryName }}</p>
        <h2>{{ selected.title }}</h2>
        <p class="document-summary">{{ selected.summary }}</p>
      </SafeMarkdown>
    </div>
  </section>
</template>

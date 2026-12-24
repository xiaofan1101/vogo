<script lang="ts" setup>
import type { DocumentCategoryItem, DocumentItem, DocumentSummaryItem } from '../api';

import { computed, nextTick, onMounted, ref, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';

import { getDocumentDetailApi, isNotFoundError } from '../api';
import NotFoundView from '../components/NotFoundView.vue';
import SafeMarkdown from '../components/SafeMarkdown.vue';
import SiteIcon from '../components/SiteIcon';
import { copy } from '../copy';
import { catalogRows, neighborDocuments, ROOT_CATEGORY } from '../docs/catalog';
import { addCopyButtons } from '../docs/code-copy';
import DocsOutline from '../docs/DocsOutline.vue';
import DocsSearch from '../docs/DocsSearch.vue';
import DocsSidebar from '../docs/DocsSidebar.vue';
import { useCategoryDocuments } from '../docs/use-category-documents';
import { useCategoryTree } from '../docs/use-category-tree';
import { notFoundPage, usePageMeta } from '../site/page-meta';

import '../docs/docs.css';

defineOptions({ name: 'PortalDocsPage' });

/** 顶层分类不超过这么多个时进入页面就全部展开；更多时只展开当前文档所在的，避免一次发很多请求。 */
const EXPAND_ALL_LIMIT = 8;

const route = useRoute();
const router = useRouter();
const tree = useCategoryTree();
const library = useCategoryDocuments();
const selected = ref<DocumentItem>();
const article = ref<HTMLElement>();
/** 地址里的文档不存在（未发布、所在分类自己或上级停用、别名错误）：显示 404 视图。 */
const missing = ref(false);
/** 读文档失败（5xx、网络断开）：正文区显示「请求失败」，不留一片空白。 */
const failed = ref(false);
const loaded = ref(false);
/** 窄屏上目录收在抽屉里。 */
const catalogOpen = ref(false);
/** 每次打开文档的序号：连点两篇时，先发出、后返回的那篇不能覆盖当前地址的文档。 */
let showVersion = 0;

const rows = computed(() =>
  catalogRows(tree.levels.value, library.lists.value, tree.expanded.value),
);
const loading = computed(() => tree.loading.value || library.loading.value);
const neighbors = computed(() => neighborDocuments(rows.value, selected.value?.id));

usePageMeta(() => {
  if (missing.value) return notFoundPage();
  const item = selected.value;
  return {
    description: item?.seoDescription || item?.summary,
    name: item ? item.seoTitle || item.title : copy.docs,
  };
});

async function expand(category: DocumentCategoryItem) {
  await Promise.all([
    tree.expand(category),
    category.documentCount > 0 ? library.ensure(category.id) : undefined,
  ]);
}

/** 地址里没有指定文档：打开第一个有文档的分类的第一篇。 */
async function openDefaultDocument(isCurrent: () => boolean) {
  const category = await tree.defaultCategory();
  if (!category) {
    selected.value = undefined;
    return;
  }
  await expand(category);
  const [first] = await library.ensure(category.id);
  if (!first) return;
  const detail = await getDocumentDetailApi(first.slug);
  if (isCurrent()) selected.value = detail.item;
}

/** 按别名打开文档：目录逐层展开到文档所在的分类，并保证能看到、能高亮这一篇。 */
async function openDocument(slug: string, isCurrent: () => boolean) {
  const { categoryPath, item } = await getDocumentDetailApi(slug);
  if (!isCurrent()) return;
  selected.value = item;
  await tree.reveal(categoryPath);
  if (categoryPath.length === 0) return;
  await library.ensure(item.categoryId);
  library.include(item);
}

async function showDocument(slug: string | undefined) {
  showVersion += 1;
  const version = showVersion;
  const isCurrent = () => version === showVersion;
  missing.value = false;
  failed.value = false;
  try {
    await (slug ? openDocument(slug, isCurrent) : openDefaultDocument(isCurrent));
  } catch (error) {
    if (!isCurrent()) return;
    selected.value = undefined;
    // 只有地址里指定的文档不存在才是 404；其他错误在正文区提示请求失败，目录照常可用。
    if (slug && isNotFoundError(error)) missing.value = true;
    else failed.value = true;
  } finally {
    if (isCurrent()) loaded.value = true;
  }
}

function toggleCategory(category: DocumentCategoryItem, expanded: boolean) {
  if (expanded) tree.collapse(category.id);
  else void expand(category);
}

function goToDocument(item: DocumentSummaryItem) {
  catalogOpen.value = false;
  void router.push(`/docs/${item.slug}`);
}

function routeSlug() {
  return route.params.slug ? String(route.params.slug) : undefined;
}

watch(
  () => route.params.slug,
  () => showDocument(routeSlug()),
);

watch(selected, async (item) => {
  await nextTick();
  if (article.value)
    addCopyButtons(article.value, { copied: copy.docsCopied, copy: copy.docsCopy });
  // 带锚点的地址：正文渲染出来之后才有目标，再滚过去。
  if (item && route.hash) {
    const id = CSS.escape(decodeURIComponent(route.hash.slice(1)));
    article.value?.querySelector(`#${id}`)?.scrollIntoView();
  }
});

onMounted(async () => {
  await tree.loadRoot();
  const roots = tree.levels.value[ROOT_CATEGORY]?.items ?? [];
  await Promise.all([
    showDocument(routeSlug()),
    ...(roots.length <= EXPAND_ALL_LIMIT ? roots.map((category) => expand(category)) : []),
  ]);
});
</script>

<template>
  <NotFoundView v-if="missing" />
  <div v-else class="docs">
    <div class="docs-bar">
      <button :aria-expanded="catalogOpen" type="button" @click="catalogOpen = !catalogOpen">
        <SiteIcon name="menu" />{{ copy.docsCatalog }}
      </button>
    </div>
    <div v-if="catalogOpen" class="docs-backdrop" @click="catalogOpen = false"></div>
    <aside class="docs-sidebar" :class="{ 'is-open': catalogOpen }">
      <DocsSearch @select="goToDocument" />
      <DocsSidebar
        :active-id="selected?.id"
        :loading="loading"
        :rows="rows"
        @load-categories="tree.loadLevel"
        @load-documents="library.loadPage"
        @navigate="catalogOpen = false"
        @toggle="toggleCategory"
      />
    </aside>
    <div class="docs-main">
      <div ref="article" class="docs-article">
        <p v-if="failed" class="empty-state" role="alert">{{ copy.requestFailed }}</p>
        <template v-else-if="selected">
          <SafeMarkdown :content="selected.content">
            <p class="docs-crumb">{{ selected.categoryName }}</p>
            <h1>{{ selected.title }}</h1>
            <p v-if="selected.summary" class="docs-summary">{{ selected.summary }}</p>
          </SafeMarkdown>
          <nav v-if="neighbors.previous || neighbors.next" class="docs-pager">
            <RouterLink v-if="neighbors.previous" :to="`/docs/${neighbors.previous.slug}`">
              <small>{{ copy.docsPrevious }}</small
              ><span>{{ neighbors.previous.title }}</span>
            </RouterLink>
            <RouterLink v-if="neighbors.next" class="is-next" :to="`/docs/${neighbors.next.slug}`">
              <small>{{ copy.docsNext }}</small
              ><span>{{ neighbors.next.title }}</span>
            </RouterLink>
          </nav>
        </template>
        <p v-else-if="loaded && !loading" class="empty-state">{{ copy.docsEmpty }}</p>
      </div>
      <div class="docs-aside">
        <DocsOutline :container="article" :content="selected?.content ?? ''" />
      </div>
    </div>
  </div>
</template>

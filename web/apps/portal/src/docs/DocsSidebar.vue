<script lang="ts" setup>
import type { DocumentCategoryItem } from '../api';
import type { CatalogRow } from './catalog';

import SiteIcon from '../components/SiteIcon';
import { copy } from '../copy';

defineOptions({ name: 'DocsSidebar' });

defineProps<{ activeId?: string; loading: boolean; rows: readonly CatalogRow[] }>();
const emit = defineEmits<{
  loadCategories: [pid: string];
  loadDocuments: [categoryId: string];
  navigate: [];
  toggle: [category: DocumentCategoryItem, expanded: boolean];
}>();

function rowKey(row: CatalogRow) {
  if (row.kind === 'category') return `c${row.category.id}`;
  if (row.kind === 'document') return `d${row.document.id}`;
  return row.kind === 'more-documents' ? `md${row.categoryId}` : `mc${row.pid}`;
}
</script>

<template>
  <nav class="docs-tree" :aria-busy="loading" :aria-label="copy.docsCatalog">
    <template v-for="row in rows" :key="rowKey(row)">
      <button
        v-if="row.kind === 'category'"
        :aria-expanded="row.expanded"
        class="docs-group"
        :class="{ 'is-root': row.depth === 0 }"
        :style="{ '--depth': row.depth }"
        type="button"
        @click="emit('toggle', row.category, row.expanded)"
      >
        <span>{{ row.category.name }}</span>
        <SiteIcon name="chevron-right" />
      </button>
      <RouterLink
        v-else-if="row.kind === 'document'"
        :aria-current="row.document.id === activeId ? 'page' : undefined"
        class="docs-link"
        :style="{ '--depth': row.depth }"
        :to="`/docs/${row.document.slug}`"
        @click="emit('navigate')"
      >
        {{ row.document.title }}
      </RouterLink>
      <button
        v-else
        class="docs-more"
        :disabled="loading"
        :style="{ '--depth': row.depth }"
        type="button"
        @click="
          row.kind === 'more-documents'
            ? emit('loadDocuments', row.categoryId)
            : emit('loadCategories', row.pid)
        "
      >
        {{ copy.loadMore }}
      </button>
    </template>
  </nav>
</template>

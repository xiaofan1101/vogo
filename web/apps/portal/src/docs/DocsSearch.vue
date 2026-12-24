<script lang="ts" setup>
import type { DocumentSummaryItem } from '../api';

import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue';

import SiteIcon from '../components/SiteIcon';
import { copy, interpolate } from '../copy';
import { useDocsSearch } from './use-docs-search';

defineOptions({ name: 'DocsSearch' });

const emit = defineEmits<{ select: [document: DocumentSummaryItem] }>();

const isMac = /mac|iphone|ipad/i.test(navigator.userAgent);
const search = useDocsSearch();
const { failed, hasMore, keyword, loading, results, searched } = search;
const dialog = ref<HTMLDialogElement>();
const input = ref<HTMLInputElement>();
const active = ref(0);
const isEmpty = computed(() => Boolean(searched.value) && results.value.length === 0);

async function open() {
  if (dialog.value?.open) return;
  dialog.value?.showModal();
  await nextTick();
  input.value?.focus();
  input.value?.select();
}

function close() {
  dialog.value?.close();
}

function choose(document: DocumentSummaryItem | undefined) {
  if (!document) return;
  close();
  emit('select', document);
}

async function move(step: number) {
  const count = results.value.length;
  if (count === 0) return;
  active.value = (active.value + step + count) % count;
  await nextTick();
  dialog.value?.querySelector('[aria-selected="true"]')?.scrollIntoView({ block: 'nearest' });
}

function onInputKeydown(event: KeyboardEvent) {
  // 输入法选词时的方向键和回车不当作操作。
  if (event.isComposing) return;
  if (event.key === 'ArrowDown') void move(1);
  else if (event.key === 'ArrowUp') void move(-1);
  else if (event.key === 'Enter') choose(results.value[active.value]);
  else return;
  event.preventDefault();
}

function onShortcut(event: KeyboardEvent) {
  if (event.key.toLowerCase() !== 'k' || !(event.metaKey || event.ctrlKey)) return;
  event.preventDefault();
  void open();
}

watch(searched, () => {
  active.value = 0;
});
onMounted(() => window.addEventListener('keydown', onShortcut));
onBeforeUnmount(() => window.removeEventListener('keydown', onShortcut));
</script>

<template>
  <button class="docs-search-button" type="button" @click="open">
    <SiteIcon name="search" />
    <span>{{ copy.search }}</span>
    <kbd>{{ isMac ? '⌘' : 'Ctrl' }} K</kbd>
  </button>
  <!-- 点到弹窗自身（而不是里面的内容）就是点了遮罩。 -->
  <dialog ref="dialog" :aria-label="copy.search" class="docs-search" @click.self="close">
    <div class="docs-search-panel">
      <div class="docs-search-field">
        <SiteIcon name="search" />
        <input
          ref="input"
          v-model="keyword"
          aria-autocomplete="list"
          aria-controls="docs-search-results"
          :aria-label="copy.searchDocs"
          autocomplete="off"
          :placeholder="copy.searchDocs"
          @keydown="onInputKeydown"
        />
        <button :aria-label="copy.close" type="button" @click="close"><SiteIcon name="x" /></button>
      </div>
      <div class="docs-search-body" :aria-busy="loading">
        <p v-if="failed" class="docs-search-note" role="alert">{{ copy.requestFailed }}</p>
        <p v-else-if="isEmpty" class="docs-search-note" role="status">
          {{ interpolate(copy.docsSearchEmpty, { keyword: searched }) }}
        </p>
        <ul v-else-if="results.length" id="docs-search-results" role="listbox">
          <li
            v-for="(item, index) in results"
            :key="item.id"
            :aria-selected="index === active"
            role="option"
            @click="choose(item)"
            @mousemove="active = index"
          >
            <SiteIcon name="file-text" />
            <div>
              <strong>{{ item.title }}</strong>
              <span v-if="item.summary">{{ item.summary }}</span>
            </div>
          </li>
        </ul>
        <button
          v-if="hasMore && !failed"
          class="docs-more"
          :disabled="loading"
          type="button"
          @click="search.loadMore()"
        >
          {{ copy.loadMore }}
        </button>
      </div>
    </div>
  </dialog>
</template>

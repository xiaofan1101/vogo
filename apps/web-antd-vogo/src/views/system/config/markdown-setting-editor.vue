<script lang="ts" setup>
import type { ScrollAnchor } from './markdown-scroll-sync';

import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue';

import { renderSafeMarkdown } from '@vben/utils';

import { $t } from '#/locales';

import { buildScrollAnchors, interpolateScroll, lineStartOffsets } from './markdown-scroll-sync';

interface Props {
  disabled?: boolean;
  value?: string;
}

/**
 * 系统配置里的 Markdown 正文（用户协议、隐私政策）：左边编辑原文，右边预览。
 * 滚动左边时右边跟着滚到对应内容：按预览里每块内容对应的原文起始行对齐，两块之间按比例过渡。
 */
const props = defineProps<Props>();
const emit = defineEmits<{ 'update:value': [value: string] }>();

// 与服务端 Markdown 配置的长度上限一致。
const MARKDOWN_MAX_LENGTH = 30_000;
// 量原文行位置时，镜像元素需要照搬文本域的这些排版样式，换行位置才一致。
const MIRRORED_STYLES = [
  'fontFamily',
  'fontSize',
  'fontStyle',
  'fontWeight',
  'letterSpacing',
  'lineHeight',
  'overflowWrap',
  'paddingBottom',
  'paddingLeft',
  'paddingRight',
  'paddingTop',
  'tabSize',
  'textIndent',
  'textTransform',
  'wordBreak',
  'wordSpacing',
] as const;

const editorPane = ref<HTMLElement>();
const preview = ref<HTMLElement>();
const html = computed(() => renderSafeMarkdown(props.value ?? '', { sourceLines: true }));
let anchors: ScrollAnchor[] | undefined;
let textarea: HTMLTextAreaElement | undefined;
let resizeObserver: ResizeObserver | undefined;

/** 各原文行滚到文本域顶部时的 scrollTop：用一个排版与文本域相同的隐藏元素量出每行的位置。 */
function measureSourceLines(area: HTMLTextAreaElement, lines: number[]): Map<number, number> {
  const style = getComputedStyle(area);
  const mirror = document.createElement('div');
  for (const name of MIRRORED_STYLES) mirror.style[name] = style[name];
  Object.assign(mirror.style, {
    border: '0',
    boxSizing: 'border-box',
    left: '-99999px',
    position: 'absolute',
    top: '0',
    visibility: 'hidden',
    whiteSpace: 'pre-wrap',
    width: `${area.clientWidth}px`,
  });
  const text = area.value;
  const starts = lineStartOffsets(text);
  const markers = new Map<number, HTMLElement>();
  let cursor = 0;
  for (const line of [...new Set(lines)].toSorted((a, b) => a - b)) {
    const offset = starts[line];
    if (offset === undefined) continue;
    mirror.append(text.slice(cursor, offset));
    const marker = document.createElement('span');
    mirror.append(marker);
    markers.set(line, marker);
    cursor = offset;
  }
  mirror.append(text.slice(cursor));
  document.body.append(mirror);
  const paddingTop = Number.parseFloat(style.paddingTop) || 0;
  const tops = new Map([...markers].map(([line, marker]) => [line, marker.offsetTop - paddingTop]));
  mirror.remove();
  return tops;
}

function measureAnchors(area: HTMLTextAreaElement, view: HTMLElement): ScrollAnchor[] {
  const blocks = [...view.querySelectorAll<HTMLElement>('[data-source-line]')];
  const lines = blocks.map((block) => Number(block.dataset.sourceLine));
  const sourceTops = measureSourceLines(area, lines);
  const paddingTop = Number.parseFloat(getComputedStyle(view).paddingTop) || 0;
  const pairs = blocks.map((block) => ({
    preview: block.offsetTop - paddingTop,
    source: sourceTops.get(Number(block.dataset.sourceLine)) ?? Number.NaN,
  }));
  return buildScrollAnchors(
    pairs,
    area.scrollHeight - area.clientHeight,
    view.scrollHeight - view.clientHeight,
  );
}

function syncPreview() {
  const view = preview.value;
  if (!textarea || !view) return;
  anchors ??= measureAnchors(textarea, view);
  view.scrollTop = interpolateScroll(anchors, textarea.scrollTop);
}

// 内容或大小变了，原先量的位置不再准，下次滚动时重新量。
function remeasure() {
  anchors = undefined;
  syncPreview();
}

watch(html, () => {
  anchors = undefined;
  void nextTick(syncPreview);
});

onMounted(() => {
  textarea = editorPane.value?.querySelector('textarea') ?? undefined;
  textarea?.addEventListener('scroll', syncPreview, { passive: true });
  resizeObserver = new ResizeObserver(remeasure);
  if (textarea) resizeObserver.observe(textarea);
  if (preview.value) resizeObserver.observe(preview.value);
});

onBeforeUnmount(() => {
  textarea?.removeEventListener('scroll', syncPreview);
  resizeObserver?.disconnect();
});
</script>

<template>
  <div class="system-config-markdown">
    <div ref="editorPane" class="system-config-markdown-pane">
      <span class="system-config-markdown-caption">{{ $t('system.texts.markdownSource') }}</span>
      <a-textarea
        :disabled="props.disabled"
        :maxlength="MARKDOWN_MAX_LENGTH"
        :rows="16"
        :value="props.value"
        show-count
        @update:value="(value: string) => emit('update:value', value)"
      />
    </div>
    <div class="system-config-markdown-pane">
      <span class="system-config-markdown-caption">{{ $t('system.texts.markdownPreview') }}</span>
      <article
        ref="preview"
        class="prose system-config-markdown-preview max-w-none"
        data-test="markdown-preview"
        v-html="html"
      ></article>
    </div>
  </div>
</template>

<style scoped>
.system-config-markdown {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(0, 1fr);
  gap: 12px;
}

.system-config-markdown-pane {
  display: flex;
  flex-direction: column;
  gap: 4px;
  min-width: 0;
}

.system-config-markdown-caption {
  font-size: 12px;
  color: hsl(var(--muted-foreground));
}

/* 预览里每块内容的 offsetTop 以预览框为基准，滚动对齐时直接拿来用。 */
.system-config-markdown-preview {
  position: relative;
  max-height: 400px;
  padding: 12px 16px;
  overflow: auto;
  border: 1px solid hsl(var(--border));
  border-radius: 6px;
}

/* 编辑区被拉到和预览一样高时，antd 让文本域占满 100% 高度，用 ::after 浮动显示的字数
 * 就被挤到框外、压在下方说明上。改成上下排列：文本域占剩余高度，字数留在框内右下角；
 * 拖动改变文本域高度时整块跟着变高。 */
.system-config-markdown :deep(.ant-input-textarea-show-count) {
  display: flex;
  flex: 1 1 auto;
  flex-direction: column;
}

.system-config-markdown :deep(.ant-input-textarea-show-count > .ant-input) {
  flex: 1 1 auto;
  height: auto;
}

.system-config-markdown :deep(.ant-input-textarea-show-count)::after {
  align-self: flex-end;
}
</style>

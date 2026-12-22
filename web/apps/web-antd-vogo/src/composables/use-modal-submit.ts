import type { Ref } from 'vue';

import { computed, onScopeDispose, ref, shallowReactive, watch } from 'vue';

import { $t } from '#/locales';

const COLLAPSE_DELAY_MS = 3000;

interface PendingSubmit {
  canCollapse: Ref<boolean>;
  timer: ReturnType<typeof setTimeout>;
}

/** 收起只隐藏弹窗。按操作对象防重，成功回调只能关闭发起请求时打开的那次弹窗。 */
export function useModalSubmit(
  open: Ref<boolean>,
  onSubmit: (close: () => void) => Promise<void>,
  target?: () => string | undefined,
) {
  const pending = shallowReactive(new Map<string | undefined, PendingSubmit>());
  const key = computed(() => target?.());
  const submitting = computed(() => pending.has(key.value));
  const canCollapse = computed(() => pending.get(key.value)?.canCollapse.value ?? false);
  const modalProps = computed(() => ({
    cancelButtonProps: { disabled: submitting.value && !canCollapse.value },
    cancelText: canCollapse.value ? $t('common.collapse') : undefined,
    closable: !submitting.value,
    confirmLoading: submitting.value,
    keyboard: !submitting.value,
    maskClosable: !submitting.value,
  }));

  let session = 0;
  watch(
    [open, key],
    () => {
      session++;
    },
    { flush: 'sync' },
  );

  async function submit() {
    if (!open.value || submitting.value) return;
    const id = key.value;
    const current = session;
    const slow = ref(false);
    const timer = setTimeout(() => {
      slow.value = true;
    }, COLLAPSE_DELAY_MS);
    pending.set(id, { canCollapse: slow, timer });
    try {
      await onSubmit(() => {
        if (current === session && open.value) open.value = false;
      });
    } finally {
      clearTimeout(timer);
      pending.delete(id);
    }
  }

  onScopeDispose(() => {
    session++;
    for (const request of pending.values()) clearTimeout(request.timer);
    pending.clear();
  });

  return { modalProps, submit, submitting };
}

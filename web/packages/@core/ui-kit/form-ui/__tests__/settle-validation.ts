import { flushPromises } from '@vue/test-utils';

/**
 * 等待表单项的异步校验完成。
 *
 * TanStack Form 即使不防抖也在 setTimeout(0) 里执行异步校验，而 flushPromises 用的是
 * setImmediate：两者谁先触发不确定，只 flushPromises 时断言可能早于校验结果。输入后先
 * flushPromises 让校验排好定时器，再等一个之后注册的 setTimeout（同延迟按注册顺序触发），
 * 最后清空校验结果落库前的微任务。
 */
export async function settleValidation() {
  await flushPromises();
  await new Promise((resolve) => setTimeout(resolve, 0));
  await flushPromises();
}

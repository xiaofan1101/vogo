import type { FormInstance } from 'ant-design-vue';
import type { ValidateErrorEntity } from 'ant-design-vue/es/form/interface';

import { nextTick } from 'vue';

/** 底栏按钮直接调用 validateFields，不经过 Ant 的原生表单提交和自动定位流程。 */
export async function validateEditorForm(
  form: Pick<FormInstance, 'scrollToField' | 'validateFields'> | undefined,
  showFields?: () => void,
): Promise<boolean> {
  if (!form) return false;
  try {
    await form.validateFields();
    return true;
  } catch (error) {
    const failure = error as undefined | ValidateErrorEntity;
    const first = failure?.errorFields?.[0];
    if (first && !failure?.outOfDate) {
      showFields?.();
      await nextTick();
      form.scrollToField(first.name, { block: 'center' });
    }
    return false;
  }
}

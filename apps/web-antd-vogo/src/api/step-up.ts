import { h, toRaw } from 'vue';

import { cloneDeep } from '@vben/utils';

import { Input, Modal } from 'ant-design-vue';

import { requestClient } from '#/api/request';
import { $t } from '#/locales';
import { MFA_CODE_PATTERN } from '#/utils/mfa';
import {
  responseErrorCode,
  STEP_UP_REQUIRED_CODE,
  StepUpInterrupted,
} from '#/utils/response-error-code';

function askOperatorCode() {
  return new Promise<string>((resolve) => {
    let code = '';
    const label = $t('security.operator');
    const dialog = Modal.confirm({
      title: label,
      autoFocusButton: null,
      content: h(Input, {
        'aria-label': label,
        autocomplete: 'one-time-code',
        autofocus: true,
        maxlength: 6,
        inputmode: 'numeric',
        placeholder: $t('core.mfa.codePlaceholder'),
        'onUpdate:value': (value: string) => {
          if (MFA_CODE_PATTERN.test(code) !== MFA_CODE_PATTERN.test(value))
            dialog.update({ okButtonProps: { disabled: !MFA_CODE_PATTERN.test(value) } });
          code = value;
        },
      }),
      okButtonProps: { disabled: true },
      onOk() {
        resolve(code);
        code = '';
      },
      onCancel() {
        code = '';
        resolve('');
      },
    });
  });
}

/** 只对显式接入复核的写操作重试一次。快照保留原目标、表单内容和版本号，不把动态码写回表单。 */
export async function stepUpPost<T = unknown>(url: string, data: object) {
  const original = cloneDeep(toRaw(data));
  try {
    return await requestClient.post<T>(url, original);
  } catch (error) {
    if (responseErrorCode(error) !== STEP_UP_REQUIRED_CODE) throw error;
    const operatorCode = await askOperatorCode();
    if (!operatorCode) throw new StepUpInterrupted(error);
    try {
      return await requestClient.post<T>(url, { ...original, operatorCode });
    } catch (error_) {
      // 请求层已提示失败。角色编辑还需要按 409 或 30005 处理版本冲突。
      throw new StepUpInterrupted(error_);
    }
  }
}

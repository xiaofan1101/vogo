import { h, toRaw } from 'vue';

import { cloneDeep } from '@vben/utils';

import { Input, Modal } from 'ant-design-vue';

import { requestClient } from '#/api/request';
import { $t } from '#/locales';
import {
  responseErrorCode,
  STEP_UP_REQUIRED_CODE,
  StepUpInterrupted,
} from '#/utils/response-error-code';

function askOperatorPassword() {
  return new Promise<string>((resolve) => {
    let password = '';
    const label = $t('security.operator');
    const dialog = Modal.confirm({
      title: label,
      autoFocusButton: null,
      content: h(Input.Password, {
        'aria-label': label,
        autocomplete: 'current-password',
        autofocus: true,
        maxlength: 128,
        'onUpdate:value': (value: string) => {
          if (!!password !== !!value) dialog.update({ okButtonProps: { disabled: !value } });
          password = value;
        },
      }),
      okButtonProps: { disabled: true },
      onOk() {
        resolve(password);
        password = '';
      },
      onCancel() {
        password = '';
        resolve('');
      },
    });
  });
}

/** 只对显式接入复核的写操作重试一次。快照保留原目标、表单内容和版本号，不把复核密码写回表单。 */
export async function stepUpPost<T = unknown>(url: string, data: object) {
  const original = cloneDeep(toRaw(data));
  try {
    return await requestClient.post<T>(url, original);
  } catch (error) {
    if (responseErrorCode(error) !== STEP_UP_REQUIRED_CODE) throw error;
    const operatorPassword = await askOperatorPassword();
    if (!operatorPassword) throw new StepUpInterrupted(error);
    try {
      return await requestClient.post<T>(url, { ...original, operatorPassword });
    } catch (error_) {
      // 请求层已提示失败。角色编辑还需要按 409 或 30005 处理版本冲突。
      throw new StepUpInterrupted(error_);
    }
  }
}

import { Modal } from 'ant-design-vue';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { revokeIdentityAccountApi, setIdentitySourceStatusApi } from '#/api/system/identity-source';
import { removeRoleMembersApi } from '#/api/system/role';
import { resetUserPasswordApi } from '#/api/system/user';
import { useTableBatchSelection } from '#/composables/use-table-batch-selection';
import { StepUpInterrupted } from '#/utils/response-error-code';

const post = vi.hoisted(() => vi.fn());
vi.mock('#/api/request', () => ({ requestClient: { post } }));
vi.mock('#/locales', () => ({ $t: (key: string) => key }));

const challenge = { response: { data: { code: 30_010 } } };

async function dialog() {
  const input = await vi.waitFor(() => {
    const field = document.querySelector<HTMLInputElement>(
      'input[autocomplete="current-password"]',
    );
    if (!field) throw new Error('waiting for password input');
    return field;
  });
  const buttons = input
    .closest('[role="dialog"]')!
    .querySelectorAll<HTMLButtonElement>('.ant-modal-confirm-btns button');
  const ok = buttons[1]!;
  expect(input.type).toBe('password');
  expect(ok.disabled).toBe(true);
  return {
    cancel: () => buttons[0]!.click(),
    async enter(value: string) {
      input.value = value;
      input.dispatchEvent(new Event('input', { bubbles: true }));
      await vi.waitFor(() => expect(ok.disabled).toBe(false));
      ok.click();
    },
  };
}

beforeEach(() => {
  post.mockReset();
});
afterEach(async () => {
  Modal.destroyAll();
  await vi.waitUntil(() => !document.querySelector('input[autocomplete="current-password"]'));
});

describe('operator verification', () => {
  it('retries a protected batch with the original targets and distinct passwords', async () => {
    post.mockRejectedValueOnce(challenge).mockResolvedValueOnce('done');
    const ids = ['1', '2'];
    const result = resetUserPasswordApi(ids, 'new pwd');
    const prompt = await dialog();
    expect(post).toHaveBeenCalledWith('/admin/user/reset-password', { ids, password: 'new pwd' });
    ids.push('3');
    await prompt.enter('my pwd');
    await expect(result).resolves.toBe('done');
    expect(post).toHaveBeenLastCalledWith('/admin/user/reset-password', {
      ids: ['1', '2'],
      password: 'new pwd',
      operatorPassword: 'my pwd',
    });
  });
  it.each([
    {
      action: 'status',
      body: { id: '9223372036854775801', status: 2, version: 7 },
      run: () => setIdentitySourceStatusApi('9223372036854775801', 7, 2),
    },
    {
      action: 'revoke',
      body: { id: '9223372036854775802' },
      run: () => revokeIdentityAccountApi('9223372036854775802'),
    },
  ])(
    'retries identity-source/$action with the original request after confirmation',
    async ({ action, body, run }) => {
      post.mockRejectedValueOnce(challenge).mockResolvedValueOnce('done');
      const result = run();
      const prompt = await dialog();
      const url = `/admin/identity-source/${action}`;
      expect(post).toHaveBeenNthCalledWith(1, url, body);
      await prompt.enter('my pwd');
      await expect(result).resolves.toBe('done');
      expect(post).toHaveBeenCalledTimes(2);
      expect(post).toHaveBeenLastCalledWith(url, { ...body, operatorPassword: 'my pwd' });
    },
  );
  it('rejects a cancelled disable without resubmitting and enables without prompting', async () => {
    post.mockRejectedValueOnce(challenge).mockResolvedValueOnce('done');
    const result = setIdentitySourceStatusApi('10', 3, 2);
    const prompt = await dialog();
    prompt.cancel();
    await expect(result).rejects.toBeInstanceOf(StepUpInterrupted);
    expect(post).toHaveBeenCalledTimes(1);
    await expect(setIdentitySourceStatusApi('12', 5, 1)).resolves.toBe('done');
    expect(post).toHaveBeenLastCalledWith('/admin/identity-source/status', {
      id: '12',
      status: 1,
      version: 5,
    });
  });
  it('cancelling makes no write attempt with a password', async () => {
    post.mockRejectedValueOnce(challenge);
    const result = removeRoleMembersApi('7', ['9']);
    const prompt = await dialog();
    prompt.cancel();
    await expect(result).rejects.toBeInstanceOf(StepUpInterrupted);
    expect(post).toHaveBeenCalledTimes(1);
  });
  it('keeps the cross-page selection on cancellation', async () => {
    post.mockRejectedValueOnce(challenge);
    const onSuccess = vi.fn();
    const batch = useTableBatchSelection({ onSuccess });
    batch.rowSelection.value.onChange(['1', '9'], [{ id: '1' }, { id: '9' }]);
    const result = batch.handleBatchAction((ids) => removeRoleMembersApi('7', ids));
    const prompt = await dialog();
    prompt.cancel();
    await result;
    expect(onSuccess).not.toHaveBeenCalled();
    expect(batch.selectedRowKeys.value).toEqual(['1', '9']);
    expect(batch.loadingAction.value).toBe('');
  });
  it('ordinary operations and unrelated errors do not prompt', async () => {
    post.mockResolvedValueOnce('done').mockRejectedValueOnce(new Error('denied'));
    await expect(resetUserPasswordApi(['1'], 'new')).resolves.toBe('done');
    await expect(resetUserPasswordApi(['2'], 'new')).rejects.toThrow('denied');
    expect(document.querySelector('[role="dialog"]')).toBeNull();
  });
  it('does not replay a rejected confirmation', async () => {
    post.mockRejectedValueOnce(challenge).mockRejectedValueOnce({
      config: { data: 'private' },
      response: { status: 403, data: { code: 30_003 } },
    });
    const result = removeRoleMembersApi('7', ['9']);
    const prompt = await dialog();
    await prompt.enter('bad');
    await expect(result).rejects.toMatchObject({ code: 30_003, status: 403 });
    await expect(result).rejects.not.toHaveProperty('config');
    expect(post).toHaveBeenCalledTimes(2);
  });
});

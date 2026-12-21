import { describe, expect, it, vi } from 'vitest';

import { useRemoteOptions } from '../use-remote-options';

describe('useRemoteOptions', () => {
  it('searches the server beyond the first page and keeps the chosen option', async () => {
    const fetch = vi.fn(async (keyword: string) =>
      keyword === '' ? [{ label: 'A', value: '1' }] : [{ label: 'Z', value: '999' }],
    );
    const remote = useRemoteOptions(fetch);

    await remote.search();
    await remote.search('z');

    expect(fetch).toHaveBeenLastCalledWith('z');
    expect(remote.options.value.map((item) => item.value)).toEqual(['999']);
    expect(remote.optionsWith(['1']).map((item) => item.label)).toEqual(['A', 'Z']);
  });

  it('still has options after a search that finds nothing', async () => {
    const remote = useRemoteOptions(async (keyword) =>
      keyword === '' ? [{ label: 'A', value: '1' }] : [],
    );
    expect(remote.hasOptions.value).toBe(false);

    await remote.search();
    await remote.search('missing');

    // 搜不到时下拉里没有可选项，但页面仍用下拉（不换成文本框、不丢掉刚输入的关键字），已选中的仍在。
    expect(remote.options.value).toEqual([]);
    expect(remote.hasOptions.value).toBe(true);
    expect(remote.optionsWith(['1']).map((item) => item.label)).toEqual(['A']);
  });

  // 编辑时选中的记录不在第一页：按编号补上名称，下拉显示名称而不是一串编号；只查没见过的编号。
  it('resolves the names of selected values that no search has returned', async () => {
    const resolveOptions = vi.fn(async (values: string[]) =>
      values.map((value) => ({ label: `User ${value}`, value })),
    );
    const remote = useRemoteOptions(async () => [{ label: 'A', value: '1' }], resolveOptions);

    await remote.search();
    await remote.resolve(['1', '500']);

    expect(resolveOptions).toHaveBeenCalledWith(['500']);
    expect(remote.optionsWith(['500']).map((item) => item.label)).toEqual(['User 500', 'A']);
    expect(remote.options.value.map((item) => item.value)).toEqual(['1']);
  });

  it('ignores a search that answers after a newer one', async () => {
    let answerOld: (value: { label: string; value: string }[]) => void = () => {};
    const remote = useRemoteOptions((keyword) =>
      keyword === 'old'
        ? new Promise((resolve) => (answerOld = resolve))
        : Promise.resolve([{ label: 'New', value: '2' }]),
    );

    const old = remote.search('old');
    await remote.search('new');
    answerOld([{ label: 'Old', value: '1' }]);
    await old;

    expect(remote.options.value.map((item) => item.label)).toEqual(['New']);
  });
});

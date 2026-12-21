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

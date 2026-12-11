import { describe, expect, it } from 'vitest';

import { defaultPreferences } from '../src/config';
import { resolveLayoutHeights } from '../src/layout-heights';

function withHeights(
  compact: boolean,
  heights: { footer: number; header: number; tabbar: number },
) {
  return {
    app: { ...defaultPreferences.app, compact },
    footer: { ...defaultPreferences.footer, height: heights.footer },
    header: { ...defaultPreferences.header, height: heights.header },
    tabbar: { ...defaultPreferences.tabbar, height: heights.tabbar },
  };
}

describe('resolveLayoutHeights', () => {
  it('uses the configured heights outside compact mode', () => {
    expect(
      resolveLayoutHeights(
        withHeights(false, { footer: 32, header: 50, tabbar: 38 }),
      ),
    ).toEqual({ footer: 32, header: 50, tabbar: 38 });
  });

  it('lowers the header, tab bar and footer in compact mode', () => {
    expect(
      resolveLayoutHeights(
        withHeights(true, { footer: 32, header: 50, tabbar: 38 }),
      ),
    ).toEqual({ footer: 28, header: 40, tabbar: 32 });
  });

  it('keeps heights that are already lower than the compact ones', () => {
    expect(
      resolveLayoutHeights(
        withHeights(true, { footer: 24, header: 36, tabbar: 30 }),
      ),
    ).toEqual({ footer: 24, header: 36, tabbar: 30 });
  });
});

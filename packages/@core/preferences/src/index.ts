/* oxlint-disable unicorn/prefer-export-from */
import type { Preferences } from './types';

import { preferencesManager } from './preferences';

export const {
  getPreferences,
  getCustomPreferences,
  getInitialCustomPreferences,
  getPreferencesExtension,
  updatePreferences,
  updateCustomPreferences,
  resetPreferences,
  clearCache,
  initPreferences,
  setTemporaryThemeMode,
} = preferencesManager;

export const preferences: Preferences = getPreferences();

export { preferencesManager };

export * from './constants';
export * from './layout-heights';
export type * from './types';
export * from './use-preferences';

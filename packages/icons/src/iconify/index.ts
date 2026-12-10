import { createIconifyIcon } from '@vben-core/icons';

import { registerOfflineIconCollections } from './offline';

registerOfflineIconCollections();

export {
  getOfflineIconNames,
  hasOfflineIconCollection,
  registerOfflineIconCollections,
} from './offline';
export * from '@vben-core/icons';

export const MdiKeyboardEsc = createIconifyIcon('mdi:keyboard-esc');

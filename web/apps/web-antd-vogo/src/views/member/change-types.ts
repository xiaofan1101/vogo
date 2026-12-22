import { $t } from '#/locales';

// 与后端写入流水时用的变更类型一致。
const BALANCE_CHANGE_TYPES = ['credit', 'debit'];
const POINTS_CHANGE_TYPES = ['adjust', 'checkin', 'data_cleared'];

export function balanceChangeOptions() {
  return BALANCE_CHANGE_TYPES.map((value) => ({
    label: $t(`operations.member.balanceChangeTypes.${value}`),
    value,
  }));
}

export function pointsChangeOptions() {
  return POINTS_CHANGE_TYPES.map((value) => ({
    label: $t(`operations.member.pointsChangeTypes.${value}`),
    value,
  }));
}

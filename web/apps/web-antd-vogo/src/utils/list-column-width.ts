/**
 * 列表的初始像素宽度。按显示内容选取，不随当前页的数据变化。
 * 标签、头像等与文字共用一列时，使用为组合内容预留空间的宽度。
 */
export const LIST_WIDTH = {
  account: 180,
  actor: 180,
  dateTime: 180,
  deptName: 180,
  email: 240,
  environment: 120,
  id: 200,
  invoiceNo: 220,
  ip: 160,
  memberUserId: 160,
  name: 220,
  nameWithBadges: 260,
  orderNo: 320,
  packageName: 200,
  personName: 160,
  phone: 140,
  postName: 180,
  roles: 240,
  sort: 90,
  status: 100,
  tenantName: 220,
  username: 160,
  usernameWithBadge: 220,
} as const;

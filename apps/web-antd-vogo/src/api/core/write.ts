// 编辑表单可暂存 id。提交时新增必须去掉主键，修改必须提供原主键。
export type CreatePayload<T> = Omit<T, 'id'> & { id?: never };
export type UpdatePayload<T> = Omit<T, 'id'> & { id: string };

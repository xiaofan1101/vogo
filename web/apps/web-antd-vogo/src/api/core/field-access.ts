import { requestClient } from '#/api/request';
export type FieldMode = 'editable' | 'hidden' | 'readonly';
export interface FieldAccess {
  modes: Record<string, Record<string, FieldMode>>;
  routes: Record<
    string,
    { inputs: Record<string, string>; queries: Record<string, string>; resource: string }
  >;
}
export function getFieldAccessApi() {
  return requestClient.get<FieldAccess>('/admin/auth/field-access');
}

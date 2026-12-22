// vogo:generated
import type { AuditInfo } from '#/api/core/audit';

import { requestClient } from '#/api/request';

export namespace GenControlMatrixApi {
  export interface ListParams {
    sortBy?: string;
    sortDirection?: 'asc' | 'desc';
    createdFrom?: string;
    createdTo?: string;
    filters?: string;
    page?: number;
    pageSize?: number;
    name?: string;
    smallValue?: number;
    quantity?: number;
    bigValue?: string;
    priceFrom?: string;
    priceTo?: string;
    memo?: string;
    icon?: string;
    color?: string;
    enabled?: boolean;
    active?: number;
    rating?: number;
    dayFrom?: string;
    dayTo?: string;
    startedAtFrom?: string;
    startedAtTo?: string;
    zonedAtFrom?: string;
    zonedAtTo?: string;
    state?: string;
    choice?: number;
    states?: string[];
    choices?: string[];
    userId?: string;
    users?: string[];
    deptId?: string;
    areaId?: string;
    phone?: string;
    email?: string;
    ip?: string;
    identityCard?: string;
    digits?: string;
    amount?: string;
    order?: string;
    keyword?: string;
    smallSwitch?: number;
    version?: number;
    smallState?: number;
    intState?: number;
    textChoice?: string;
    smallChoice?: number;
  }

  export interface Item extends AuditInfo {
    id: string;
    name?: string;
    smallValue?: number;
    quantity?: number;
    bigValue?: string;
    price?: string;
    memo?: string;
    body?: string;
    icon?: string;
    color?: string;
    enabled?: boolean;
    active?: number;
    rating?: number;
    day?: string;
    startedAt?: string;
    zonedAt?: string;
    state?: string;
    choice?: number;
    states?: string[];
    choices?: string[];
    userId?: string;
    users?: string[];
    deptId?: string;
    areaId?: string;
    photo?: string;
    photoName?: string;
    photoUrl?: string;
    photos?: string[];
    photosName?: string;
    photosUrl?: string;
    fileId?: string;
    fileIdName?: string;
    fileIdUrl?: string;
    files?: string[];
    filesName?: string;
    filesUrl?: string;
    phone?: string;
    email?: string;
    ip?: string;
    identityCard?: string;
    digits?: string;
    amount?: string;
    order?: string;
    keyword?: string;
    smallSwitch?: number;
    version?: number;
    smallState?: number;
    intState?: number;
    textChoice?: string;
    smallChoice?: number;
  }

  export interface EditParams {
    id?: string;
    name?: string;
    smallValue?: number;
    quantity?: number;
    bigValue?: string;
    price?: string;
    memo?: string;
    body?: string;
    icon?: string;
    color?: string;
    enabled?: boolean;
    active?: number;
    rating?: number;
    day?: string;
    startedAt?: string;
    zonedAt?: string;
    state?: string;
    choice?: number;
    states?: string[];
    choices?: string[];
    userId?: string;
    users?: string[];
    deptId?: string;
    areaId?: string;
    photo?: string;
    photos?: string[];
    fileId?: string;
    files?: string[];
    payload?: unknown;
    phone?: string;
    email?: string;
    ip?: string;
    identityCard?: string;
    digits?: string;
    amount?: string;
    order?: string;
    keyword?: string;
    smallSwitch?: number;
    version?: number;
    smallState?: number;
    intState?: number;
    textChoice?: string;
    smallChoice?: number;
  }

  export interface Detail extends EditParams {
    photoUrl?: string;
    photosUrls?: string[];
    fileIdUrl?: string;
    filesUrls?: string[];
  }

  export interface ListResult {
    items: Item[];
    total: number;
  }
}

export async function getGenControlMatrixListApi(params: GenControlMatrixApi.ListParams) {
  return requestClient.get<GenControlMatrixApi.ListResult>(
    '/admin/gencheck/gen_control_matrix/list',
    { params },
  );
}

/** 按 id 取编辑表单的完整数据（全部可编辑字段），列表行只有进列表的字段。 */
export async function getGenControlMatrixDetailApi(id: string) {
  return requestClient.get<GenControlMatrixApi.Detail>(
    '/admin/gencheck/gen_control_matrix/detail',
    { params: { id } },
  );
}

export async function createGenControlMatrixApi(
  data: Omit<GenControlMatrixApi.EditParams, 'id'> & { id?: never },
) {
  return requestClient.post('/admin/gencheck/gen_control_matrix/create', data);
}

export async function updateGenControlMatrixApi(
  data: Omit<GenControlMatrixApi.EditParams, 'id'> & { id: string },
) {
  return requestClient.post('/admin/gencheck/gen_control_matrix/update', data);
}

export async function deleteGenControlMatrixApi(ids: string[]) {
  return requestClient.post('/admin/gencheck/gen_control_matrix/delete', { ids });
}

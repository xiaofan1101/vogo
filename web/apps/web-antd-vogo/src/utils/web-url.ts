/**
 * Only absolute http(s) addresses may be opened as links. Values stored by other users
 * could otherwise use javascript:, data: or protocol-relative addresses.
 */
export function isWebUrl(value: null | string | undefined): value is string {
  if (!value) {
    return false;
  }
  try {
    const url = new URL(value);
    return (url.protocol === 'http:' || url.protocol === 'https:') && !!url.host;
  } catch {
    return false;
  }
}

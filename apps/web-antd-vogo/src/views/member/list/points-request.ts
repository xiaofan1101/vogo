export interface PointsIntent {
  memberId: string;
  points: number;
  reason: string;
}

// Keep uncertain requests for this browser tab, including dialog reopen/reload.
// Only a confirmed success releases the key. The storage key contains a digest,
// not the member details, reason, or authentication token.
export function createPointsRequests(storage: Storage, cryptoApi: Crypto = crypto) {
  async function storageKey(scope: string, intent: PointsIntent) {
    const bytes = new TextEncoder().encode(
      JSON.stringify([scope, intent.memberId, intent.points, intent.reason]),
    );
    const digest = await cryptoApi.subtle.digest('SHA-256', bytes);
    return `vogo:points:${[...new Uint8Array(digest)]
      .map((value) => value.toString(16).padStart(2, '0'))
      .join('')}`;
  }
  return {
    async prepare(scope: string, intent: PointsIntent) {
      const key = await storageKey(scope, intent);
      const pending = storage.getItem(key);
      if (pending && /^[\w-]{16,64}$/.test(pending)) return pending;
      const requestId = cryptoApi.randomUUID();
      storage.setItem(key, requestId);
      return requestId;
    },
    async complete(scope: string, intent: PointsIntent) {
      storage.removeItem(await storageKey(scope, intent));
    },
  };
}

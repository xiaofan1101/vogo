Reads the configuration currently published in a namespace and returns key-value pairs.

## Request

- Method and path: `GET /api/v1/configs/{appId}/{cluster}/{namespace}`
- Header: `Authorization: Bearer <API Token>`
- Path parameters:
  - `appId`: code of the config app, which must be the app in your business scope;
  - `cluster`: cluster code, usually `default`;
  - `namespace`: namespace name, which must be on the namespace allowlist of your business scope.
- Query parameter: `releaseKey` (optional): the release the client already has; returns `304` when nothing changed.

## Response

```json
{ "appId": "order-service", "cluster": "default", "namespaceName": "application", "releaseKey": "20261221-0001", "configurations": { "db.host": "10.0.0.8" } }
```

Encrypted items are returned in plain text. Call this API from your server only and store the values safely.

## Common errors

- `403`: invalid or expired token, inactive app, API not granted, source IP not allowed, or request outside the business scope;
- `429`: the app's per-minute limit or daily quota is used up.

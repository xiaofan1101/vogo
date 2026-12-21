Long-polls for configuration changes: returns when a namespace publishes new configuration, otherwise waits about 60 seconds and returns `304`, after which the client starts the next request.

## Request

- Method and path: `GET /api/v1/notifications/v2`
- Header: `Authorization: Bearer <API Token>`
- Query parameters:
  - `appId`, `cluster`: the same as for reading configuration;
  - `notifications`: a JSON array such as `[{"namespaceName":"application","notificationId":-1}]`, where `notificationId` is the last notification the client knows.

## Response

```json
[{ "namespaceName": "application", "notificationId": 102 }]
```

After a change, call the read configuration API to fetch the new values. Each token can hold at most 500 long polls at a time; beyond that the request fails and you should back off and retry.

## Common errors

- `403`: invalid or expired token, inactive app, API not granted, source IP not allowed, or request outside the business scope;
- `429`: the app's daily quota is used up.

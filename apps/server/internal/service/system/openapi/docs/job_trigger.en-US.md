Triggers one run of the job in your business scope.

## Request

- Method and path: `POST /api/v1/job/trigger`
- Headers: `Authorization: Bearer <API Token>`, `Content-Type: application/json`
- Body:

```json
{ "requestId": "external-request-001", "params": {} }
```

`requestId` (at most 64 characters) makes the call idempotent: the same request ID creates only one run of the job, and repeated requests return the same run; `params` are the job parameters.

## Response

```json
{ "executionId": "2135036415040294912", "accepted": true }
```

## Common errors

- `403`: invalid or expired token, inactive app, API not granted, source IP not allowed, or the job is disabled or does not allow API triggers;
- `429`: the app's per-minute limit or daily quota is used up.

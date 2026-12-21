Reads the configuration currently published in a namespace as a file and returns the raw text.

## Request

- Method and path: `GET /api/v1/configfiles/{format}/{appId}/{cluster}/{namespace}`
- Header: `Authorization: Bearer <API Token>`
- Path parameters: `format` is `properties`, `json`, `yaml`, `yml` or `text` and must match the namespace format; the others are the same as for reading configuration.

## Response

The body is the raw configuration file, with `Content-Type` set by format. Returns `304` when nothing changed (with `releaseKey`).

## Common errors

- `403`: invalid or expired token, inactive app, API not granted, source IP not allowed, or request outside the business scope;
- `429`: the app's per-minute limit or daily quota is used up.

# Notify contract

`--notify URL` sends one POST after a successful vacuum.

- Method: `POST`
- Content type: `application/json`
- Success: any `2xx` response
- Failure: non-2xx response or transport error exits `1`

Body fields:

| Field | Type | Meaning |
| --- | --- | --- |
| `database` | string | Database path passed to the CLI. |
| `pages_requested` | number | Value of `--pages`. |
| `before` | object | Page count, freelist count, and page size before vacuum. |
| `after` | object | Page count, freelist count, and page size after vacuum. |
| `reclaimed` | number | Drop in freelist count, floored at zero. |
| `elapsed_ms` | number | Wall-clock duration of the operation. |

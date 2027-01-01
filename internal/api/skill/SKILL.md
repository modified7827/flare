# Flare AI Skill

Manage bookmarks and applications on a self-hosted Flare startpage through its HTTP API.

## Connection

- Base URL: the Flare instance origin, e.g. `http://127.0.0.1:5005`
- Auth header on every API call: `X-API-Token: {TOKEN}` (or `Authorization: Bearer {TOKEN}`)
- Token: shown on the Flare settings page 「AI 集成」 (or supplied via `FLARE_API_TOKEN`)
- API must be enabled: settings → AI 集成 → 第三方 API 服务 = 是

Check first:

```
GET /api/health        → {"ok":true,"data":{"version":"...","api":true}}   (no token needed)
GET /api/skill.zip     → this skill pack                                   (no token needed)
```

Requests to a local instance MUST bypass HTTP proxies — env proxies will hijack loopback requests into 502s. In Python use `ProxyHandler({})` (client.py already does this); in curl add `--noproxy '*'`.

## API (all JSON)

| Method | Path | Body | Effect |
|---|---|---|---|
| GET    | /api/bookmarks        | `?collection=bookmarks\|apps` | Flat list of items `{name,url,icon?,desc?,category?,category_name?,private}` |
| GET    | /api/bookmarks/check  | `?url=` | Exact-URL existence check |
| GET    | /api/categories       | `?collection=` | Category list `{id,name}` |
| POST   | /api/bookmarks        | `{url,name?,category?,collection?,private?,icon?,desc?}` | Create item |
| PATCH  | /api/bookmarks        | `{url,new_url?,name?,category?,private?,icon?,desc?}` | Update item (keyed by `url`) |
| DELETE | /api/bookmarks        | `{url,collection?}` | Delete item by URL |
| POST   | /api/bookmarks/move   | `{url,category}` | Move item into category |
| POST   | /api/batch            | `{ops:[{op:"create\|update\|delete\|move",...}]}` | Bulk ops — per-item `[{index,ok,...}]` result, never fails wholesale |
| GET    | /api/recyclebin       | - | Bin entries `{id,name,url,collection,category?,deleted_at}` |
| POST   | /api/recyclebin/restore | `{ids:[..]}` | Restore items to their original collection |
| DELETE | /api/recyclebin       | `{ids:[..]}` or `{all:true}` | Purge permanently (irreversible — confirm with user) |

`collection` defaults to `bookmarks`; use `apps` for the applications page items.
`category` is a category **id** (from `/api/categories`); `private:true` hides the item in PUBLIC mode.

## Response shape

`{"ok":true,"data":...}` or `{"ok":false,"error":"...","detail":"..."}`.
`401` = missing/invalid token; `403` = API disabled.

## Bulk workflow (classification etc.)

For mass operations: **always batch, never loop single calls**.

1. `GET /api/bookmarks` — pull the flat list in ONE call
2. Classify/decide locally
3. `POST /api/batch` with `{"ops":[...]}` — e.g. `{op:"move",url,category}` / `{op:"create",url,name}` / `{op:"update",url,name|desc}` / `{op:"delete",url}`
4. Retry only the `index` entries that returned `ok:false`; everything else already landed

## Safety contract

- Prefer `move`/`update` over `delete` when the goal is reorganization.
- `delete` moves items to the recycle bin (no automatic expiry, 500-entry cap, manual cleanup on the recycle bin page) — restorable via `/api/recyclebin/restore`.
- `DELETE /api/recyclebin` purges permanently — never call it without explicit user confirmation.
- Never guess a category id — resolve names via `GET /api/categories` first.

## Client

- `client.py` — zero-dependency Python client (`FlareClient` class)
- `client.mjs` — zero-dependency Node/fetch client

```python
from client import FlareClient
c = FlareClient("http://127.0.0.1:5005", "{TOKEN}")
print(c.list_items())
```

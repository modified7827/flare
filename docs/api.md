# Flare 第三方接入 API

面向快捷指令、浏览器扩展、AI agent 的书签/应用读写接口（对应上游 issue #47）。
在「设置 → AI 集成」开启并查看令牌；令牌文件为 `.flare-api-token`（0600，与 config.yml 同目录），
也可用 `FLARE_API_TOKEN` 环境变量固定。

## 鉴权

每个 API 请求携带其一：

```
Authorization: Bearer <token>
X-API-Token: <token>
```

开关未启用时 /api/* 一律 404（不暴露 API 面）；令牌缺失或错误一律 401。

## 响应契约

`{"ok":true,"data":...}` 或 `{"ok":false,"error":"...","detail":"..."}`。
条目自然键为 **URL**（归一化后比较：无 scheme 自动补 `https://`，host 小写）。

## 端点

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/api/health` | 探活，免令牌 → `{version, api}` |
| GET | `/api/bookmarks?collection=` | 列表；collection = `bookmarks`（默认）\| `apps` |
| GET | `/api/bookmarks/check?url=` | 查重 → `{exists, item?}` |
| GET | `/api/categories` | 书签分类清单 `{id,name,private}` |
| POST | `/api/bookmarks` | 新增 `{url, name?, category?, collection?, private?, icon?, desc?, strategy?}` |
| PATCH | `/api/bookmarks` | 更新 `{url, new_url?, name?, category?, icon?, desc?, private?}` |
| DELETE | `/api/bookmarks` | 删除 `{url, collection?}`（或 `?url=`） |
| POST | `/api/bookmarks/move` | 移动分类 `{url, category}`；category 为空移出分类，不存在自动创建 |
| POST | `/api/batch` | 批量 `{ops:[{op:"create|update|delete|move", ...}]}`（≤500，逐项返回 ok/error） |

## 行为约定

- **新增去重**：同 URL 已存在 → 409 `duplicate`；`strategy:"update"` 覆盖合并、`"skip"` 幂等跳过。
- **分类**：`category` 传名称（或已有 id），不存在自动创建 `api-N`；apps 集合无分类。
- **私有条目**：免登录模式（`FLARE_DISABLE_LOGIN`）下 `private:true` 一律 409 `private_blocked`
  ——私有内容要求先启用登录，与迁移页同一安全规则；API 也永不把已有私有标记降级。
- **并发**：写入走与编辑器相同的快照+版本校验原子提交，冲突返回 409 `conflict` 可重试。
- **入库 URL**：归一化后存储（自动补 `https://`），响应里回显归一化结果。

## 示例

```bash
TOKEN=$(cat /app/.flare-api-token)
curl -s -H "Authorization: Bearer $TOKEN" http://flare:5005/api/bookmarks \
  -H 'Content-Type: application/json' \
  -d '{"url":"nas.local:9000","name":"NAS","category":"内网"}'
# → {"ok":true,"data":{"action":"added","collection":"bookmarks","url":"nas.local:9000"}}
```

iOS 快捷指令：「获取 URL 内容」→ POST `http://<host>:5005/api/bookmarks`，
头部 `Authorization: Bearer <token>`，JSON 正文 `{"url":"<剪贴板>","name":"<标题>"}`。

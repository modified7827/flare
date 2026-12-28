#!/usr/bin/env python3
# -*- coding: utf-8 -*-
# Flare API 客户端（零依赖，仅标准库）。用法见 SKILL.md。

import json
import urllib.parse
import urllib.request


class FlareClient:
    def __init__(self, base: str, token: str):
        self.base = base.rstrip("/")
        self.token = token
        # 显式禁用代理：本地实例请求必须直连，环境代理会把 loopback 劫持成 502
        self._opener = urllib.request.build_opener(urllib.request.ProxyHandler({}))

    def _req(self, method: str, path: str, body=None, params=None, auth=True):
        url = self.base + path
        if params:
            url += "?" + urllib.parse.urlencode(params)
        data = json.dumps(body).encode("utf-8") if body is not None else None
        req = urllib.request.Request(url, data=data, method=method)
        if auth:
            req.add_header("X-API-Token", self.token)
        req.add_header("Content-Type", "application/json")
        with self._opener.open(req, timeout=30) as resp:
            return json.loads(resp.read().decode("utf-8"))

    def health(self):
        return self._req("GET", "/api/health", auth=False)

    def list_items(self, collection: str = "bookmarks"):
        return self._req("GET", "/api/bookmarks", params={"collection": collection})

    def check(self, url: str):
        return self._req("GET", "/api/bookmarks/check", params={"url": url})

    def categories(self, collection: str = "bookmarks"):
        return self._req("GET", "/api/categories", params={"collection": collection})

    def create(self, url: str, name: str = "", **kw):
        body = {"url": url, **kw}
        if name:
            body["name"] = name
        return self._req("POST", "/api/bookmarks", body)

    def update(self, url: str, **kw):
        return self._req("PATCH", "/api/bookmarks", {"url": url, **kw})

    def delete(self, url: str, collection: str = ""):
        body = {"url": url}
        if collection:
            body["collection"] = collection
        return self._req("DELETE", "/api/bookmarks", body)

    def move(self, url: str, category: str):
        return self._req("POST", "/api/bookmarks/move", {"url": url, "category": category})

    def batch(self, ops: list):
        return self._req("POST", "/api/batch", {"ops": ops})

    def recyclebin(self):
        return self._req("GET", "/api/recyclebin")

    def restore(self, ids: list):
        return self._req("POST", "/api/recyclebin/restore", {"ids": ids})

    def purge(self, ids: list = None, all: bool = False):
        return self._req("DELETE", "/api/recyclebin", {"all": True} if all else {"ids": ids or []})


if __name__ == "__main__":
    import sys
    base = sys.argv[1] if len(sys.argv) > 1 else "http://127.0.0.1:5005"
    token = sys.argv[2] if len(sys.argv) > 2 else ""
    c = FlareClient(base, token)
    print(c.health())

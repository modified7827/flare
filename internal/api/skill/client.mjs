// Flare API 客户端（零依赖，Node ≥18 或现代浏览器 fetch）。用法见 SKILL.md。

export class FlareClient {
  constructor(base, token) {
    this.base = base.replace(/\/+$/, "");
    this.token = token;
  }

  async _req(method, path, body, params, auth = true) {
    const url = new URL(this.base + path);
    if (params) for (const [k, v] of Object.entries(params)) url.searchParams.set(k, v);
    const headers = { "Content-Type": "application/json" };
    if (auth) headers["X-API-Token"] = this.token;
    const resp = await fetch(url, {
      method,
      headers,
      body: body === undefined ? undefined : JSON.stringify(body),
    });
    return resp.json();
  }

  health() { return this._req("GET", "/api/health", undefined, undefined, false); }
  listItems(collection = "bookmarks") { return this._req("GET", "/api/bookmarks", undefined, { collection }); }
  check(url) { return this._req("GET", "/api/bookmarks/check", undefined, { url }); }
  categories(collection = "bookmarks") { return this._req("GET", "/api/categories", undefined, { collection }); }
  create(url, name, extra = {}) { return this._req("POST", "/api/bookmarks", { url, ...(name ? { name } : {}), ...extra }); }
  update(url, fields = {}) { return this._req("PATCH", "/api/bookmarks", { url, ...fields }); }
  delete(url, collection) { return this._req("DELETE", "/api/bookmarks", collection ? { url, collection } : { url }); }
  move(url, category) { return this._req("POST", "/api/bookmarks/move", { url, category }); }
  batch(ops) { return this._req("POST", "/api/batch", { ops }); }
  recyclebin() { return this._req("GET", "/api/recyclebin"); }
  restore(ids) { return this._req("POST", "/api/recyclebin/restore", { ids }); }
  purge(ids, all = false) { return this._req("DELETE", "/api/recyclebin", all ? { all: true } : { ids }); }
}

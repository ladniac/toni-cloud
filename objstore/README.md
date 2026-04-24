# objstore

**Import:** `github.com/toni-cloud/objstore`

Server-side client: presign against the Toni SDK, then direct upload/delete to object storage; reads are either public (CDN) or private (presigned GET). For **AI/coding agents** (tables, contract, file map, pitfalls) see **[`AGENTS.md`](AGENTS.md)** when integrating or driving tools.

---

## Quick reference

| | `objstore.Public` | `objstore.Private` |
|---|-------------------|-------------------|
| `NewFromEnv(...)` | `NewFromEnv(Public)` | `NewFromEnv(Private)` |
| `TONI_PUBLIC_STORAGE_BASE_URL` in env | usually **required** (public read) | **optional** (empty is OK) |
| `Put(ctx, path, …)` | second arg is relative **path** (no `AppName/` prefix) | same |
| `Put` returns + `Get` / `GetWithOptions` / `Delete` / `PublicURL` / `PresignGet` | full **key** (`{AppName}/` + path) | same |
| `Put` second return | public URL | always `""` |
| `PublicURL(key)` | `base` + `key` | `""` |
| `KeyToPath(key)` | key → relative path for this client’s `AppName` | same |
| SDK paths (pattern) | `…/v1/objstore/public/presign-put` (and delete) | `…/v1/objstore/private/presign-put` (and delete, get) |

**Rule:** all presign calls run on the **app backend** only, not in the browser.

**Local:** set `TONI_ENV=local` — unset `TONI_ENV` is **not** local (see [Integrating from an application](AGENTS.md#integrating-from-an-application) in `AGENTS.md`). Files under `.toni-obj-storage/public` or `…/private` (or `TONI_LOCAL_STORAGE_DIR`). `Public` and `Private` are both supported; use **two** clients in local if you need both.

**Remote `Put`:** bodies are read fully so S3/R2 get `Content-Length` (see [AGENTS.md invariant 6](AGENTS.md#invariants-do-not-break)).

---

## Public — examples

**Minimum env:** `TONI_APP_NAME`, `TONI_SECRET`, `TONI_SDK_URL`, `TONI_PUBLIC_STORAGE_BASE_URL`.

```go
import "github.com/toni-cloud/objstore"

client, err := objstore.NewFromEnv(objstore.Public)
```

```go
client, err := objstore.New(objstore.Config{
    AppName:       "myapp",
    Secret:        os.Getenv("TONI_SECRET"),
    SDKURL:        os.Getenv("TONI_SDK_URL"),
    PublicBaseURL: "https://pub.example.com",
    Access:        objstore.Public, // zero = Public
})
```

```go
key, publicURL, err := client.Put(ctx, "public/gallery/photo.jpg", "image/jpeg", file)
data, err := client.Get(ctx, key)
err = client.Delete(ctx, key) // same full key as Get; not the Put path
u := client.PublicURL(key)
```

---

## Private — examples

**Env:** `TONI_APP_NAME`, `TONI_SECRET`, `TONI_SDK_URL`; `TONI_PUBLIC_STORAGE_BASE_URL` can be empty if you do not need public URLs.

```go
client, err := objstore.NewFromEnv(objstore.Private)
```

```go
client, err := objstore.New(objstore.Config{
    AppName: "myapp", Secret: "…", SDKURL: "http://127.0.0.1:8787",
    PublicBaseURL: "", Access: objstore.Private,
})
```

```go
// import "time"
key, _, err := client.Put(ctx, "private/docs/scan.pdf", "application/pdf", r) // publicURL = ""
_ = client.PublicURL(key) // ""
ttl := 30 * time.Minute
opts := objstore.GetOptions{PresignTTL: &ttl}
b, err := client.GetWithOptions(ctx, key, opts)
pres, err := client.PresignGet(ctx, key, opts) // pres.URL for redirects without server-side read
_ = b
_ = pres
err = client.Delete(ctx, key)
```

`GetOptions.PresignTTL` must be in `(0, objstore.MaxPresignGetTTL]` (7 days). Omitted: SDK default presign lifetime.

---

## Local filesystem

`TONI_ENV=local` — other Toni env vars are optional; defaults: app name `local`, public base `http://127.0.0.1` when `Public`.

```go
c, err := objstore.NewFromEnv(objstore.Public)
```

---

For presign path compatibility, env semantics (`TONI_ENV`), key format in your DB, and S3 `Content-Length` behavior, use **[`AGENTS.md`](AGENTS.md)** (not only this README). For HTTP request bodies on the SDK server, use the SDK docs.

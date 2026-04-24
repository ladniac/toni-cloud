# objstore

**Import:** `github.com/toni-cloud/objstore`

Server-side client: presign against the Toni SDK, then direct upload/delete to object storage; reads are either public (CDN) or private (presigned GET). For **AI/coding agents** (tables, contract, file map, pitfalls) see **[`AGENTS.md`](AGENTS.md)** when integrating or driving tools.

---

## Quick reference

| | `objstore.Public` | `objstore.Private` |
|---|-------------------|-------------------|
| `NewFromEnv(...)` | `NewFromEnv(Public)` | `NewFromEnv(Private)` |
| `TONI_PUBLIC_STORAGE_BASE_URL` in env | usually **required** (public read) | **optional** (empty is OK) |
| `Put` second return | public URL | always `""` |
| `PublicURL(key)` | `base` + `key` | `""` |
| `Get` | HTTP GET to public URL | `POST …/v1/storage/private/presign-get` then request to the object |
| SDK paths (pattern) | `…/v1/storage/public/presign-put` (and delete) | `…/v1/storage/private/presign-put` (and delete, get) |

**Rule:** all presign calls run on the **app backend** only, not in the browser.

**Local:** `TONI_ENV=local` requires **`Public`**; root directory `TONI_LOCAL_STORAGE_DIR` or `.storage`.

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
err = client.Delete(ctx, "public/gallery/photo.jpg")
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
key, _, err := client.Put(ctx, "private/docs/scan.pdf", "application/pdf", r) // publicURL = ""
_ = client.PublicURL(key) // ""
b, err := client.Get(ctx, key) // backend-only read path
err = client.Delete(ctx, "private/docs/scan.pdf")
```

---

## Local filesystem

`TONI_ENV=local` and `NewFromEnv(Public)` (plus `TONI_APP_NAME` and `TONI_PUBLIC_STORAGE_BASE_URL`). `Private` with local is rejected at init.

```go
c, err := objstore.NewFromEnv(objstore.Public)
```

---

For HTTP request bodies, headers, and details, use the SDK docs or the app’s `storage.md` if present.

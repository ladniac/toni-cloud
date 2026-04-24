# objstore — agent instructions (AI / coding agents)

**Go module:** `github.com/toni-cloud/objstore`. **Package:** `objstore` (flat layout, single import path).

## Source files (where logic lives)

| File | Purpose |
|------|---------|
| [`client.go`](client.go) | `Client`, `New`, `Config`, presign (`presignAPIPath`), `Put` / `Delete` / `PublicURL` / `KeyToPath` |
| [`get.go`](get.go) | `Get`, `GetWithOptions`, `PresignGet`, `GetOptions` / `PresignGetResult`, `MaxPresignGetTTL`, `ttl_seconds` for presign-get |
| [`env.go`](env.go) | `NewFromEnv(access)` / `MustFromEnv` — environment variable wiring |
| [`access.go`](access.go) | `Access`, `Public`, `Private` |
| [`local.go`](local.go) | `TONI_ENV=local`, `.toni-obj-storage/public` or `…/private`, `TONI_LOCAL_STORAGE_DIR` |
| [`path.go`](path.go) | Relative object path validation |
| [`errors.go`](errors.go) | `HTTPError` |

## Invariants (do not break)

1. **Presign only on the Toni app backend** — never from the browser or client JS.
2. **Paths for `Put`:** relative, no leading `/`, no `..` path segments (e.g. `public/gallery/a.jpg`). The Toni SDK presign endpoints still take this **path** in JSON; the Go client derives it from the object **key** where needed.
3. **Keys** returned by `Put` use the app prefix (e.g. `myapp/public/...` or `local/...` with local defaults). `Get`, `Delete`, `PublicURL`, and `PresignGet` use that same full **key**. The **path** argument to `Put` is relative (no app prefix); [`KeyToPath`](client.go) maps key → path. `PublicURL` is `PublicBaseURL` + `key` when `Access == Public`; `""` when `Private`.
4. **Local mode:** on-disk under `.toni-obj-storage/public` (Public) or `.toni-obj-storage/private` (Private) unless `TONI_LOCAL_STORAGE_DIR` points at an explicit root. With `NewFromEnv`, only `TONI_ENV=local` is required; other Toni vars are optional (defaults: `AppName=local`, `PublicBaseURL=http://127.0.0.1` for Public).
5. **Toni SDK HTTP paths** (scope depends on `Access` on the client):
   - **Public:** `/v1/objstore/public/presign-put`, `/v1/objstore/public/presign-delete` (default read path: HTTP GET to the public URL, not presign-get in the usual story).
   - **Private:** `/v1/objstore/private/presign-put`, `/v1/objstore/private/presign-delete`, `/v1/objstore/private/presign-get` (used by `Get`).

Implementation: `presignAPIPrefix` + scope + operation in [`client.go`](client.go) (`Client.presignAPIPath`).

6. **Remote `Put` to presigned S3/R2 URL:** the HTTP client must send a **known body length** (`Content-Length`, not `Transfer-Encoding: chunked`). Callers often pass an `io.Reader` without a size (e.g. multipart file). [`Client.Put`](client.go) therefore buffers the full body with `io.ReadAll` before `http.NewRequest`, then sets `ContentLength` and `GetBody` on the request. **Do not** pass a “blind” stream directly to the upload `Do()` — S3-compatible APIs (including Cloudflare R2) respond with **411 MissingContentLength** if chunking is used. Trade-off: full object in memory for the duration of the upload.

## Environment variables (truth table)

| Variable | Required when |
|----------|----------------|
| `TONI_APP_NAME` | `NewFromEnv` when **not** `TONI_ENV=local` (if unset locally, default `local`) |
| `TONI_SECRET` | `NewFromEnv` when **not** `TONI_ENV=local` |
| `TONI_SDK_URL` | `NewFromEnv` when **not** `TONI_ENV=local` |
| `TONI_PUBLIC_STORAGE_BASE_URL` | `NewFromEnv` when not local **and** `Public` (if local Public and unset, default `http://127.0.0.1`) |
| `TONI_ENV` | Optional; `local` → on-disk files, no other Toni vars required |
| `TONI_LOCAL_STORAGE_DIR` | Optional; if empty in local mode, use `.toni-obj-storage/public` or `…/private` (see [client.go `New`](client.go)) |

## API (short)

- `NewFromEnv(access Access) (*Client, error)` — `access` must be `Public` or `Private`.
- `Put(ctx, path, contentType, body) (key, publicURL, err)` — for Private, `publicURL` is `""`.
- `Get` / `GetWithOptions` — Private (remote): presign-get (`ttl_seconds` when `GetOptions.PresignTTL` set) + request; Public: HTTP GET; local: read file.
- `PresignGet` — private remote only: presign-get without downloading bytes (return URL for redirects).
- `Delete(ctx, key)` — same **key** as `Get` (full key from `Put`), not the relative upload path.
- `KeyToPath(key)` — relative path for this client’s `AppName` (inverse of the key shape from `Put`); errors if the key is not under `AppName`.
- `PublicURL(key)` — `""` when `Private` (remote).

### Put path vs Get / Delete key (one mental model)

| | Example (app `myapp`) | Local default app name `local` |
|---|------------------------|--------------------------------|
| **Put** second arg (path) | `public/gallery/a.jpg` | `public/gallery/a.jpg` |
| **Key** (returned by Put, used by Get / Delete / `PublicURL`) | `myapp/public/gallery/a.jpg` | `local/public/gallery/a.jpg` |

After `Put`, either **store `key` in the DB** or store **path** plus a fixed rule to rebuild the key (`AppName` + `/` + path). Do not mix columns without a clear convention.

## Common integration mistakes

- Calling `Get` or `Delete` with a relative **path** instead of the full **key** → `keyToStoragePath` / `KeyToPath` mismatch. Use the `key` from `Put`, or `KeyToPath` only when you must recover the path.
- Calling `Get` in Private mode with a `key` that lacks the `AppName/` prefix → `keyToStoragePath` error.
- Expecting a public browser URL for Private objects; serve bytes from your own route instead; `PublicURL` is empty.
- Assuming `Private` in local has a public URL; `PublicURL` is `""` (read via `Get` from disk).
- Building image URLs from `path` instead of from `key` / `PublicURL` — see `storage.md` in the app repo.
- **Streaming the upload body to the presigned URL without `Content-Length`:**
  411 from R2/S3; keep buffering in `Put` (see invariant 6) or reintroduce an equivalent (e.g. `*os.File` + `Size` from `Stat` only when you can prove length without reading all bytes).

## Repo search keywords

`presignAPIPath`, `v1/objstore`, `TONI_PUBLIC_STORAGE`, `objstore.Public`, `objstore.Private`, `presign-get`, `X-Toni-App-Name`.

## Integrating from an application

1. **`TONI_ENV` is not implied.** [`NewFromEnv`](env.go) uses [`isLocalEnv`](local.go): only the string `local` (case-insensitive) enables filesystem mode. **Empty or unset `TONI_ENV` means *remote* mode** — `TONI_APP_NAME`, `TONI_SECRET`, and `TONI_SDK_URL` are required. If your dev story is “no env vars → local” (e.g. `go run` with no config), set `os.Setenv("TONI_ENV", "local")` before `NewFromEnv`, or call [`New`](client.go) with `Env: "local"` explicitly. Do not assume the library infers local from “missing secret”.

2. **Local: use two clients when you have both public and private objects.** In local mode, `objstore.Public` and `objstore.Private` use **different** default roots under [`.toni-obj-storage/…`](local.go). A single `Public` client is wrong for `private/…` paths (and the opposite). `NewFromEnv(Public)` and `NewFromEnv(Private)` are cheap to call twice.

3. **Database:** store **either** the full object **key** **or** the relative **path** from `Put`, and use the same representation everywhere (with `AppName` / `TONI_APP_NAME` aligned with [`Config.AppName`](client.go)). `Get` and `Delete` always take the full **key**. If the DB holds `path`, build `key` as `{AppName}/` + `path` before calling them. [`KeyToPath`](client.go) is for the opposite (recover the upload path from a stored `key`).

4. **Public read in the browser:** In **remote** `Public` mode, `PublicURL` / the second return from `Put` is a real HTTP URL for `<img src="…">` when `TONI_PUBLIC_STORAGE_BASE_URL` points at a host that already serves the bucket (CDN or public origin). In **local** mode, files live on disk; `PublicURL` is still `PublicBaseURL` + key, but nothing answers that URL unless you run a static file server (or similar) for that base. If you are not serving files that way, use a backend route that calls [`Get`](get.go) on the public client and returns bytes (same pattern as for private object URLs).

## More narrative / examples

See [`README.md`](README.md)

# objstore — agent instructions (AI / coding agents)

**Go module:** `github.com/toni-cloud/objstore`. **Package:** `objstore` (flat layout, single import path).

## Source files (where logic lives)

| File | Purpose |
|------|---------|
| [`client.go`](client.go) | `Client`, `New`, `Config`, presign (`presignAPIPath`), `Put` / `Delete` / `PublicURL` |
| [`get.go`](get.go) | `Get`, `GetWithOptions`, `PresignGet`, `GetOptions` / `PresignGetResult`, `MaxPresignGetTTL`, `ttl_seconds` for presign-get |
| [`env.go`](env.go) | `NewFromEnv(access)` / `MustFromEnv` — environment variable wiring |
| [`access.go`](access.go) | `Access`, `Public`, `Private` |
| [`local.go`](local.go) | `TONI_ENV=local`, `.toni-obj-storage/public` or `…/private`, `TONI_LOCAL_STORAGE_DIR` |
| [`path.go`](path.go) | Relative object path validation |
| [`errors.go`](errors.go) | `HTTPError` |

## Invariants (do not break)

1. **Presign only on the Toni app backend** — never from the browser or client JS.
2. **Paths for `Put` / `Delete`:** relative, no leading `/`, no `..` path segments (e.g. `public/gallery/a.jpg`).
3. **Keys** returned by the SDK / `Put` use the app prefix (e.g. `myapp/public/...` or `local/...` with local defaults). `PublicURL` is `PublicBaseURL` + `key` when `Access == Public`; `""` when `Private`.
4. **Local mode:** on-disk under `.toni-obj-storage/public` (Public) or `.toni-obj-storage/private` (Private) unless `TONI_LOCAL_STORAGE_DIR` points at an explicit root. With `NewFromEnv`, only `TONI_ENV=local` is required; other Toni vars are optional (defaults: `AppName=local`, `PublicBaseURL=http://127.0.0.1` for Public).
5. **Toni SDK HTTP paths** (scope depends on `Access` on the client):
   - **Public:** `/v1/objstore/public/presign-put`, `/v1/objstore/public/presign-delete` (default read path: HTTP GET to the public URL, not presign-get in the usual story).
   - **Private:** `/v1/objstore/private/presign-put`, `/v1/objstore/private/presign-delete`, `/v1/objstore/private/presign-get` (used by `Get`).

Implementation: `presignAPIPrefix` + scope + operation in [`client.go`](client.go) (`Client.presignAPIPath`).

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
- `Delete(ctx, path)` — same `path` as for upload.
- `PublicURL(key)` — `""` when `Private` (remote).

## Common integration mistakes

- Calling `Get` in Private mode with a `key` that lacks the `AppName/` prefix → `keyToStoragePath` error.
- Expecting a public browser URL for Private objects; serve bytes from your own route instead; `PublicURL` is empty.
- Assuming `Private` in local has a public URL; `PublicURL` is `""` (read via `Get` from disk).
- Building image URLs from `path` instead of from `key` / `PublicURL` — see `storage.md` in the app repo.

## Repo search keywords

`presignAPIPath`, `v1/objstore`, `TONI_PUBLIC_STORAGE`, `objstore.Public`, `objstore.Private`, `presign-get`, `X-Toni-App-Name`.

## More narrative / examples

See [`README.md`](README.md) and the app’s `storage.md` if present.

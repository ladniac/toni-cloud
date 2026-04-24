# objstore — agent instructions (AI / coding agents)

**Go module:** `github.com/toni-cloud/objstore`. **Package:** `objstore` (flat layout, single import path).

## Source files (where logic lives)

| File | Purpose |
|------|---------|
| [`client.go`](client.go) | `Client`, `New`, `Config`, presign (`presignAPIPath`), `Put` / `Get` / `Delete` / `PublicURL` |
| [`env.go`](env.go) | `NewFromEnv(access)` / `MustFromEnv` — environment variable wiring |
| [`access.go`](access.go) | `Access`, `Public`, `Private` |
| [`local.go`](local.go) | `TONI_ENV=local`, `.storage` / `TONI_LOCAL_STORAGE_DIR` |
| [`path.go`](path.go) | Relative object path validation |
| [`errors.go`](errors.go) | `HTTPError` |

## Invariants (do not break)

1. **Presign only on the Toni app backend** — never from the browser or client JS.
2. **Paths for `Put` / `Delete`:** relative, no leading `/`, no `..` path segments (e.g. `public/gallery/a.jpg`).
3. **Keys** returned by the SDK / `Put` use the app prefix (e.g. `myapp/public/...`). `PublicURL` is `PublicBaseURL` + `key` only when `Access == Public` and not in local mode.
4. **Local mode:** `objstore.Public` only. `Private` with `TONI_ENV=local` fails in `New` / `NewFromEnv`.
5. **Toni SDK HTTP paths** (scope depends on `Access` on the client):
   - **Public:** `/v1/storage/public/presign-put`, `/v1/storage/public/presign-delete` (default read path: HTTP GET to the public URL, not presign-get in the usual story).
   - **Private:** `/v1/storage/private/presign-put`, `/v1/storage/private/presign-delete`, `/v1/storage/private/presign-get` (used by `Get`).

Implementation: `Client.presignAPIPath("presign-put" | "presign-get" | "presign-delete")` in [`client.go`](client.go).

## Environment variables (truth table)

| Variable | Required when |
|----------|----------------|
| `TONI_APP_NAME` | Always (for `NewFromEnv`) |
| `TONI_SECRET` | Always **except** `TONI_ENV=local` |
| `TONI_SDK_URL` | Always **except** `TONI_ENV=local` |
| `TONI_PUBLIC_STORAGE_BASE_URL` | If `NewFromEnv(Public)` **or** `TONI_ENV=local`; optional for `NewFromEnv(Private)` (may be empty) |
| `TONI_ENV` | Optional; `local` → on-disk files |
| `TONI_LOCAL_STORAGE_DIR` | Optional; defaults to `.storage` in local mode |

## API (short)

- `NewFromEnv(access Access) (*Client, error)` — `access` must be `Public` or `Private`.
- `Put(ctx, path, contentType, body) (key, publicURL, err)` — for Private, `publicURL` is `""`.
- `Get(ctx, key)` — Private: presign-get + request; Public: HTTP GET to `PublicURL(key)`; local: read file.
- `Delete(ctx, path)` — same `path` as for upload.
- `PublicURL(key)` — `""` when `Private` (remote).

## Common integration mistakes

- Calling `Get` in Private mode with a `key` that lacks the `AppName/` prefix → `keyToStoragePath` error.
- Expecting a public browser URL for Private objects; serve bytes from your own route instead; `PublicURL` is empty.
- Using `Private` with `TONI_ENV=local` — invalid.
- Building image URLs from `path` instead of from `key` / `PublicURL` — see `storage.md` in the app repo.

## Repo search keywords

`presignAPIPath`, `TONI_PUBLIC_STORAGE`, `objstore.Public`, `objstore.Private`, `presign-get`, `X-Toni-App-Name`.

## More narrative / examples

See [`README.md`](README.md) and the app’s `storage.md` if present.

package objstore

// Access controls how the client builds read URLs and [Client.Get] behavior.
type Access int

const (
	// Public uses TONI_PUBLIC_STORAGE_BASE_URL; [Client.Put] returns a stable [Client.PublicURL] for the key;
	// [Client.Get] fetches that URL.
	Public Access = iota
	// Private uses presigned GET to the object store; [Client.Put] returns an empty "public"
	// string (no stable unauthenticated URL); [Client.Get] calls presign-get then downloads.
	// Incompatible with TONI_ENV=local — use [Public] for local dev.
	Private
)

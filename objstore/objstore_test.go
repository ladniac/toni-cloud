package objstore

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPut_presignThenUpload(t *testing.T) {
	t.Parallel()
	var gotBody []byte
	var gotCT string
	objectSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut {
			t.Errorf("object request method %q", r.Method)
		}
		gotCT = r.Header.Get("Content-Type")
		var err error
		gotBody, err = io.ReadAll(r.Body)
		if err != nil {
			t.Fatal(err)
		}
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(objectSrv.Close)

	sdkSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/storage/public/presign-put" {
			t.Errorf("sdk path %q", r.URL.Path)
		}
		_ = json.NewEncoder(w).Encode(presignResponse{
			URL:    objectSrv.URL + "/object",
			Method: http.MethodPut,
			Headers: map[string]string{
				"X-Custom": "1",
			},
			Key: "myapp/public/gallery/a.jpg",
		})
	}))
	t.Cleanup(sdkSrv.Close)

	c, err := New(Config{
		AppName:       "myapp",
		Secret:        "sekret",
		SDKURL:        sdkSrv.URL,
		PublicBaseURL: "https://cdn.example",
	})
	if err != nil {
		t.Fatal(err)
	}

	payload := []byte("hello-object")
	key, pub, err := c.Put(context.Background(), "public/gallery/a.jpg", "image/jpeg", strings.NewReader(string(payload)))
	if err != nil {
		t.Fatal(err)
	}
	if key != "myapp/public/gallery/a.jpg" {
		t.Fatalf("key %q", key)
	}
	wantURL := "https://cdn.example/myapp/public/gallery/a.jpg"
	if pub != wantURL {
		t.Fatalf("publicURL %q want %q", pub, wantURL)
	}
	if string(gotBody) != string(payload) {
		t.Fatalf("upload body %q", gotBody)
	}
	if gotCT != "image/jpeg" {
		t.Fatalf("content-type %q", gotCT)
	}
}

func TestDelete_presignThenDelete(t *testing.T) {
	t.Parallel()
	deleteHit := false
	objectSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete {
			t.Errorf("object method %q", r.Method)
		}
		deleteHit = true
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(objectSrv.Close)

	sdkSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/storage/public/presign-delete" {
			t.Errorf("sdk path %q", r.URL.Path)
		}
		_ = json.NewEncoder(w).Encode(presignResponse{
			URL:    objectSrv.URL + "/object",
			Method: http.MethodDelete,
			Headers: map[string]string{
				"X-Auth": "token",
			},
			Key: "myapp/public/gallery/a.jpg",
		})
	}))
	t.Cleanup(sdkSrv.Close)

	c, err := New(Config{
		AppName:       "myapp",
		Secret:        "sekret",
		SDKURL:        sdkSrv.URL,
		PublicBaseURL: "https://cdn.example",
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Delete(context.Background(), "public/gallery/a.jpg"); err != nil {
		t.Fatal(err)
	}
	if !deleteHit {
		t.Fatal("delete not executed")
	}
}

func TestGet_publicURL(t *testing.T) {
	t.Parallel()
	want := []byte("file-bytes")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/prefixed/key.jpg" {
			t.Fatalf("path %q", r.URL.Path)
		}
		_, _ = w.Write(want)
	}))
	t.Cleanup(srv.Close)

	c, err := New(Config{
		AppName:       "x",
		Secret:        "y",
		SDKURL:        "http://127.0.0.1:1",
		PublicBaseURL: srv.URL,
	})
	if err != nil {
		t.Fatal(err)
	}
	got, err := c.Get(context.Background(), "prefixed/key.jpg")
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(want) {
		t.Fatalf("body %q", got)
	}
}

func TestValidateRelativePath(t *testing.T) {
	t.Parallel()
	for _, path := range []string{"", "/abs", "a/../b"} {
		if err := validateRelativePath(path); err == nil {
			t.Fatalf("path %q: want error", path)
		}
	}
	if err := validateRelativePath("public/photo..jpg"); err != nil {
		t.Fatal(err)
	}
	if err := validateRelativePath("public/a.jpg"); err != nil {
		t.Fatal(err)
	}
}

func TestNewFromEnv_privateWithoutPublicBaseURL(t *testing.T) {
	t.Setenv("TONI_APP_NAME", "app")
	t.Setenv("TONI_SECRET", "s")
	t.Setenv("TONI_SDK_URL", "http://127.0.0.1:9")
	// no TONI_PUBLIC_STORAGE_BASE_URL

	_, err := NewFromEnv(Private)
	if err != nil {
		t.Fatal(err)
	}
}

func TestNewFromEnv(t *testing.T) {
	t.Setenv("TONI_APP_NAME", "app")
	t.Setenv("TONI_SECRET", "s")
	t.Setenv("TONI_SDK_URL", "http://127.0.0.1:9")
	t.Setenv("TONI_PUBLIC_STORAGE_BASE_URL", "https://pub")

	c, err := NewFromEnv(Public)
	if err != nil {
		t.Fatal(err)
	}
	if c.public != "https://pub" {
		t.Fatalf("public base %q", c.public)
	}
}

func TestLocalPutGetDelete(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	c, err := New(Config{
		AppName:       "myapp",
		PublicBaseURL: "http://localhost:9/static",
		Env:           "local",
		LocalRoot:     root,
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	key, pub, err := c.Put(ctx, "public/x.bin", "application/octet-stream", strings.NewReader("payload"))
	if err != nil {
		t.Fatal(err)
	}
	if key != "myapp/public/x.bin" {
		t.Fatalf("key %q", key)
	}
	if want := "http://localhost:9/static/myapp/public/x.bin"; pub != want {
		t.Fatalf("publicURL %q want %q", pub, want)
	}
	got, err := c.Get(ctx, key)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "payload" {
		t.Fatalf("get %q", got)
	}
	if err := c.Delete(ctx, "public/x.bin"); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Get(ctx, key); err == nil {
		t.Fatal("want error after delete")
	}
}

func TestNewFromEnv_localSkipsSDKSecrets(t *testing.T) {
	t.Setenv("TONI_APP_NAME", "app")
	t.Setenv("TONI_ENV", "local")
	t.Setenv("TONI_PUBLIC_STORAGE_BASE_URL", "http://127.0.0.1:9/pub")
	t.Setenv("TONI_LOCAL_STORAGE_DIR", t.TempDir())

	c, err := NewFromEnv(Public)
	if err != nil {
		t.Fatal(err)
	}
	if !c.local {
		t.Fatal("expected local client")
	}
	if c.sdk != nil {
		t.Fatal("expected no SDK URL in local mode")
	}
}

func TestGet_privatePresignGet(t *testing.T) {
	t.Parallel()
	want := []byte("secret-payload")
	objectSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("method %q", r.Method)
		}
		_, _ = w.Write(want)
	}))
	t.Cleanup(objectSrv.Close)

	sdkSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/storage/private/presign-get" {
			t.Errorf("presign path %q", r.URL.Path)
		}
		_ = json.NewEncoder(w).Encode(presignResponse{
			URL:     objectSrv.URL + "/s",
			Method:  http.MethodGet,
			Headers: map[string]string{},
			Key:     "myapp/public/a.jpg",
		})
	}))
	t.Cleanup(sdkSrv.Close)

	c, err := New(Config{
		AppName:       "myapp",
		Secret:        "sek",
		SDKURL:        sdkSrv.URL,
		Access:        Private,
		PublicBaseURL: "",
	})
	if err != nil {
		t.Fatal(err)
	}
	if c.public != "" {
		t.Fatalf("want empty public base, got %q", c.public)
	}
	if !c.private {
		t.Fatal("expected private client")
	}
	got, err := c.Get(context.Background(), "myapp/public/a.jpg")
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(want) {
		t.Fatalf("body %q", got)
	}
}

func TestPut_privateReturnsNoPublicURL(t *testing.T) {
	t.Parallel()
	upload := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(upload.Close)
	sdkSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(presignResponse{
			URL:     upload.URL + "/o",
			Method:  http.MethodPut,
			Headers: map[string]string{},
			Key:     "app/doc.pdf",
		})
	}))
	t.Cleanup(sdkSrv.Close)

	c, err := New(Config{AppName: "app", Secret: "s", SDKURL: sdkSrv.URL, Access: Private, PublicBaseURL: ""})
	if err != nil {
		t.Fatal(err)
	}
	key, pub, err := c.Put(context.Background(), "doc.pdf", "application/pdf", strings.NewReader("x"))
	if err != nil {
		t.Fatal(err)
	}
	if key != "app/doc.pdf" {
		t.Fatalf("key %q", key)
	}
	if pub != "" {
		t.Fatalf("public URL should be empty for private, got %q", pub)
	}
}

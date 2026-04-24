package objstore

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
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
		if r.URL.Path != "/v1/objstore/public/presign-put" {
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
		if r.URL.Path != "/v1/objstore/public/presign-delete" {
			t.Errorf("sdk path %q", r.URL.Path)
		}
		var body struct {
			Path string `json:"path"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode presign-delete body: %v", err)
		} else if body.Path != "public/gallery/a.jpg" {
			t.Errorf("presign-delete path %q, want public/gallery/a.jpg", body.Path)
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
	if err := c.Delete(context.Background(), "myapp/public/gallery/a.jpg"); err != nil {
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

func TestKeyToPath(t *testing.T) {
	t.Parallel()
	c, err := New(Config{AppName: "myapp", Secret: "s", SDKURL: "http://127.0.0.1:1", PublicBaseURL: "https://x"})
	if err != nil {
		t.Fatal(err)
	}
	p, err := c.KeyToPath("myapp/public/gallery/a.jpg")
	if err != nil {
		t.Fatal(err)
	}
	if p != "public/gallery/a.jpg" {
		t.Fatalf("path %q", p)
	}
	if _, err := c.KeyToPath("otherapp/public/gallery/a.jpg"); err == nil {
		t.Fatal("wrong app prefix: want error")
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

func TestLocalPrivatePutGetDelete(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	c, err := New(Config{
		AppName:   "myapp",
		Env:       "local",
		Access:    Private,
		LocalRoot: root,
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	key, pub, err := c.Put(ctx, "private/x.bin", "application/octet-stream", strings.NewReader("secret"))
	if err != nil {
		t.Fatal(err)
	}
	if pub != "" {
		t.Fatalf("publicURL %q want empty for private", pub)
	}
	if c.PublicURL(key) != "" {
		t.Fatal("PublicURL should be empty for local private")
	}
	got, err := c.Get(ctx, key)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "secret" {
		t.Fatalf("get %q", got)
	}
	if err := c.Delete(ctx, key); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Get(ctx, key); err == nil {
		t.Fatal("want error after delete")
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
	if err := c.Delete(ctx, key); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Get(ctx, key); err == nil {
		t.Fatal("want error after delete")
	}
}

func TestNewFromEnv_localSkipsSDKSecrets(t *testing.T) {
	t.Setenv("TONI_ENV", "local")
	// TONI_APP_NAME, TONI_SECRET, TONI_SDK_URL, TONI_PUBLIC_STORAGE_BASE_URL optional for local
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
	if c.cfg.AppName != "local" {
		t.Fatalf("AppName %q, want default local", c.cfg.AppName)
	}
}

func TestNewFromEnv_localOnlyToniEnv(t *testing.T) {
	for _, k := range []string{
		"TONI_APP_NAME", "TONI_SECRET", "TONI_SDK_URL",
		"TONI_PUBLIC_STORAGE_BASE_URL", "TONI_LOCAL_STORAGE_DIR",
	} {
		t.Setenv(k, "")
	}
	t.Setenv("TONI_ENV", "local")

	c, err := NewFromEnv(Public)
	if err != nil {
		t.Fatal(err)
	}
	if !c.local {
		t.Fatal("expected local")
	}
	if c.localRoot == "" {
		t.Fatal("expected localRoot")
	}
	if c.public != "http://127.0.0.1" {
		t.Fatalf("default public base %q", c.public)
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
		if r.URL.Path != "/v1/objstore/private/presign-get" {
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

func TestGetWithOptions_presignTTLInRequestBody(t *testing.T) {
	t.Parallel()
	var got struct {
		Path       string `json:"path"`
		TTLSeconds *int   `json:"ttl_seconds,omitempty"`
	}
	objectSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("ok"))
	}))
	t.Cleanup(objectSrv.Close)

	sdkSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Errorf("decode body: %v", err)
		}
		_ = json.NewEncoder(w).Encode(presignResponse{
			URL:    objectSrv.URL + "/o",
			Method: http.MethodGet,
			Key:    "myapp/public/a.jpg",
		})
	}))
	t.Cleanup(sdkSrv.Close)

	c, err := New(Config{AppName: "myapp", Secret: "s", SDKURL: sdkSrv.URL, Access: Private})
	if err != nil {
		t.Fatal(err)
	}
	ttl := time.Hour
	_, err = c.GetWithOptions(context.Background(), "myapp/public/a.jpg", GetOptions{PresignTTL: &ttl})
	if err != nil {
		t.Fatal(err)
	}
	if got.Path != "public/a.jpg" {
		t.Fatalf("path %q", got.Path)
	}
	if got.TTLSeconds == nil || *got.TTLSeconds != 3600 {
		t.Fatalf("ttl_seconds %+v", got.TTLSeconds)
	}
}

func TestGetWithOptions_rejectsInvalidPresignTTL(t *testing.T) {
	t.Parallel()
	c, err := New(Config{AppName: "x", Secret: "s", SDKURL: "http://127.0.0.1:1", Access: Private})
	if err != nil {
		t.Fatal(err)
	}
	neg := -time.Minute
	_, err = c.GetWithOptions(context.Background(), "x/k", GetOptions{PresignTTL: &neg})
	if err == nil {
		t.Fatal("want error for negative ttl")
	}
	tooLong := MaxPresignGetTTL + time.Second
	_, err = c.GetWithOptions(context.Background(), "x/k", GetOptions{PresignTTL: &tooLong})
	if err == nil {
		t.Fatal("want error for ttl > max")
	}
}

func TestPresignGet_noDownload(t *testing.T) {
	t.Parallel()
	sdkSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(presignResponse{
			URL:    "https://example.com/signed",
			Method: http.MethodGet,
			Key:    "app/private/f.pdf",
		})
	}))
	t.Cleanup(sdkSrv.Close)
	c, err := New(Config{AppName: "app", Secret: "s", SDKURL: sdkSrv.URL, Access: Private})
	if err != nil {
		t.Fatal(err)
	}
	res, err := c.PresignGet(context.Background(), "app/private/f.pdf", GetOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if res.URL != "https://example.com/signed" || res.Key != "app/private/f.pdf" {
		t.Fatalf("res %+v", res)
	}
}

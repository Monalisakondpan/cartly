package storage

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Both stores must behave the same: put, refuse overwrites, serve, delete.
func checkBlobs(t *testing.T, b Blobs, name string) {
	t.Helper()
	ctx := context.Background()
	img := pngBytes(t)
	if err := b.Put(ctx, name, "image/png", img); err != nil {
		t.Fatalf("put: %v", err)
	}
	t.Cleanup(func() { b.Delete(ctx, name) })
	if err := b.Put(ctx, name, "image/png", []byte("other")); !errors.Is(err, ErrBlobExists) {
		t.Errorf("an existing file must never be overwritten, got %v", err)
	}

	srv := NewFileServer(b)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/uploads/"+name, nil))
	if rec.Code != http.StatusOK || rec.Body.String() != string(img) {
		t.Fatalf("serve: got %d, %d bytes", rec.Code, rec.Body.Len())
	}
	if ct := rec.Header().Get("Content-Type"); ct != "image/png" {
		t.Errorf("content type %q", ct)
	}
	if rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Error("missing nosniff header")
	}

	if err := b.Delete(ctx, name); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if err := b.Delete(ctx, name); err != nil {
		t.Errorf("deleting a missing file must not fail: %v", err)
	}
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/uploads/"+name, nil))
	if rec.Code != http.StatusNotFound {
		t.Errorf("deleted file: want 404, got %d", rec.Code)
	}
}

func TestDiskBlobs(t *testing.T) {
	checkBlobs(t, DiskBlobs{Dir: t.TempDir()}, name(1))
}

func TestPGBlobs(t *testing.T) {
	l, _ := testLedger(t)
	checkBlobs(t, PGBlobs{DB: l.DB}, name(2))
}

// With Postgres storage, an upload through the handler is visible to a
// second server sharing the database, as it would be behind a load balancer.
func TestUpload_PostgresStorageIsSharedBetweenServers(t *testing.T) {
	l, _ := testLedger(t)
	serverA, serverB := PGBlobs{DB: l.DB}, PGBlobs{DB: l.DB}

	rec := httptest.NewRecorder()
	NewUploadHandler("http://api.test", nil, serverA).ServeHTTP(rec, uploadRequest(t, "a.png", pngBytes(t), "owner"))
	if rec.Code != http.StatusCreated {
		t.Fatalf("upload: %d %s", rec.Code, rec.Body)
	}
	var body struct{ URL string }
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	path := strings.TrimPrefix(body.URL, "http://api.test")
	t.Cleanup(func() { serverA.Delete(context.Background(), path[len("/uploads/"):]) })

	rec = httptest.NewRecorder()
	NewFileServer(serverB).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("the other server can't see the upload: %d (%s)", rec.Code, path)
	}
}

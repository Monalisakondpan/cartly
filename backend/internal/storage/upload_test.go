package storage

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cartly/backend/internal/auth"
)

func pngBytes(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.RGBA{255, 0, 0, 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// uploadRequest builds a multipart upload. role "" means not logged in.
func uploadRequest(t *testing.T, filename string, content []byte, role string) *http.Request {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	part, err := mw.CreateFormFile("file", filename)
	if err != nil {
		t.Fatal(err)
	}
	part.Write(content)
	mw.Close()

	req := httptest.NewRequest(http.MethodPost, "/upload", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	if role != "" {
		ctx := context.WithValue(req.Context(), auth.UserContextKey, &auth.UserContext{UserID: "1", Role: role})
		req = req.WithContext(ctx)
	}
	return req
}

func doUpload(t *testing.T, req *http.Request) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	NewUploadHandler("http://api.test", nil, DiskBlobs{Dir: DefaultUploadDir}).ServeHTTP(rec, req)
	return rec
}

func uploadedFiles(t *testing.T) []string {
	t.Helper()
	entries, _ := os.ReadDir(DefaultUploadDir)
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

func TestUpload_AcceptsImageFromOwner(t *testing.T) {
	t.Chdir(t.TempDir())
	// The client claims .html, but the bytes are a PNG: the saved name must use .png.
	rec := doUpload(t, uploadRequest(t, "photo.html", pngBytes(t), "owner"))
	if rec.Code != http.StatusCreated {
		t.Fatalf("want 201, got %d: %s", rec.Code, rec.Body)
	}
	var resp map[string]string
	json.Unmarshal(rec.Body.Bytes(), &resp)
	if !strings.HasPrefix(resp["url"], "http://api.test/uploads/") || !strings.HasSuffix(resp["url"], ".png") {
		t.Errorf("unexpected url %q", resp["url"])
	}
	files := uploadedFiles(t)
	if len(files) != 1 || filepath.Ext(files[0]) != ".png" || len(files[0]) != 32+4 {
		t.Errorf("want one random-named .png file, got %v", files)
	}
}

func TestUpload_RejectsAnonymous(t *testing.T) {
	t.Chdir(t.TempDir())
	rec := doUpload(t, uploadRequest(t, "a.png", pngBytes(t), ""))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("want 401, got %d", rec.Code)
	}
	if len(uploadedFiles(t)) != 0 {
		t.Error("nothing may be written for an anonymous upload")
	}
}

func TestUpload_RejectsCustomers(t *testing.T) {
	t.Chdir(t.TempDir())
	if rec := doUpload(t, uploadRequest(t, "a.png", pngBytes(t), "customer")); rec.Code != http.StatusUnauthorized {
		t.Fatalf("want 401 for a customer, got %d", rec.Code)
	}
}

func TestUpload_RejectsScriptableFiles(t *testing.T) {
	t.Chdir(t.TempDir())
	cases := map[string][]byte{
		"evil.html": []byte("<html><script>alert(document.cookie)</script></html>"),
		"evil.svg":  []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`),
		"evil.png":  []byte("<script>alert(1)</script>"), // lies about its extension
		"run.exe":   append([]byte("MZ"), make([]byte, 100)...),
	}
	for name, content := range cases {
		rec := doUpload(t, uploadRequest(t, name, content, "owner"))
		if rec.Code != http.StatusUnsupportedMediaType {
			t.Errorf("%s: want 415, got %d", name, rec.Code)
		}
	}
	if files := uploadedFiles(t); len(files) != 0 {
		t.Errorf("rejected files must not be stored, found %v", files)
	}
}

func TestUpload_RejectsOversizedFile(t *testing.T) {
	t.Chdir(t.TempDir())
	big := append(pngBytes(t), make([]byte, MaxUploadBytes+1)...)
	rec := doUpload(t, uploadRequest(t, "big.png", big, "owner"))
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("want 413, got %d", rec.Code)
	}
	if files := uploadedFiles(t); len(files) != 0 {
		t.Errorf("oversized file must not be stored, found %v", files)
	}
}

func TestUpload_RejectsGet(t *testing.T) {
	rec := httptest.NewRecorder()
	NewUploadHandler("x", nil, DiskBlobs{Dir: DefaultUploadDir}).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/upload", nil))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("want 405, got %d", rec.Code)
	}
}

func TestFileServer_NoListingAndSafeHeaders(t *testing.T) {
	t.Chdir(t.TempDir())
	const img = "0123456789abcdef0123456789abcdef.png"
	os.MkdirAll(DefaultUploadDir, 0o755)
	os.WriteFile(filepath.Join(DefaultUploadDir, img), pngBytes(t), 0o644)
	os.WriteFile(filepath.Join(DefaultUploadDir, "notes.txt"), []byte("x"), 0o644)
	srv := NewFileServer(DiskBlobs{Dir: DefaultUploadDir})

	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/uploads/", nil))
	if rec.Code != http.StatusNotFound {
		t.Errorf("directory listing must be disabled, got %d", rec.Code)
	}

	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/uploads/"+img, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("want 200 for an existing image, got %d", rec.Code)
	}
	if rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Error("missing nosniff header")
	}
	if !strings.Contains(rec.Header().Get("Content-Security-Policy"), "sandbox") {
		t.Error("missing sandboxing CSP header")
	}
}

func TestFileServer_ServesOnlyGeneratedNames(t *testing.T) {
	t.Chdir(t.TempDir())
	os.MkdirAll(DefaultUploadDir, 0o755)
	os.WriteFile(filepath.Join(DefaultUploadDir, "notes.txt"), []byte("secret"), 0o644)
	srv := NewFileServer(DiskBlobs{Dir: DefaultUploadDir})
	for _, path := range []string{"/uploads/notes.txt", "/uploads/../go.mod", "/uploads/x/0123456789abcdef0123456789abcdef.png"} {
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s: want 404, got %d", path, rec.Code)
		}
	}
}

func TestIsUploadedImageURL(t *testing.T) {
	base := "https://api.cartly.dev"
	good := base + "/uploads/0123456789abcdef0123456789abcdef.png"
	if !IsUploadedImageURL(base, good) || !IsUploadedImageURL(base+"/", good) {
		t.Errorf("own upload rejected: %s", good)
	}
	for _, bad := range []string{
		"https://evil.example/pixel.png",
		"https://api.cartly.dev.evil.example/uploads/0123456789abcdef0123456789abcdef.png",
		base + "/uploads/../secret.png",
		base + "/uploads/0123456789abcdef0123456789abcdef.svg",
		base + "/uploads/0123456789abcdef0123456789abcdef.png?x=1",
		base + "/uploads/sub/0123456789abcdef0123456789abcdef.png",
		"javascript:alert(1)",
		"http://api.cartly.dev/uploads/0123456789abcdef0123456789abcdef.png",
	} {
		if IsUploadedImageURL(base, bad) {
			t.Errorf("accepted %s", bad)
		}
	}
}

package storage

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"cartly/backend/internal/auth"

	"github.com/rs/zerolog/log"
)

const uploadDir = "./uploads"

// MaxUploadBytes caps a single image upload at 5 MB.
const MaxUploadBytes = 5 << 20

// allowedImageTypes maps the content type detected from the file's own bytes
// to the extension it is saved with. SVG is deliberately absent: it can carry
// JavaScript, so serving an uploaded SVG would allow stored XSS.
var allowedImageTypes = map[string]string{
	"image/jpeg": ".jpg",
	"image/png":  ".png",
	"image/gif":  ".gif",
	"image/webp": ".webp",
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(body)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func randomName() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// NewUploadHandler accepts one product image from a logged-in store owner.
// It must be mounted behind auth.Middleware so the caller is known.
//
// Protections:
//   - only authenticated owners may upload (stops anonymous disk filling)
//   - the request body is capped at MaxUploadBytes
//   - the file type is detected from its bytes, not from the name or the
//     client's Content-Type, and only raster images are accepted
//   - the stored name is random and its extension comes from the detected
//     type, so a client cannot choose ".html" or overwrite another file
//   - with a ledger, every upload is recorded against its seller and
//     refused once the seller's upload limit is reached
func NewUploadHandler(baseURL string, ledger Ledger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		user := auth.GetUserFromContext(r.Context())
		if user == nil || user.Role != "owner" {
			writeError(w, http.StatusUnauthorized, "you must be logged in as a store owner to upload images")
			return
		}

		// Leave a little room for the multipart headers around the file.
		r.Body = http.MaxBytesReader(w, r.Body, MaxUploadBytes+1<<20)
		file, header, err := r.FormFile("file")
		if err != nil {
			var tooBig *http.MaxBytesError
			if errors.As(err, &tooBig) {
				writeError(w, http.StatusRequestEntityTooLarge, "image must be 5 MB or smaller")
				return
			}
			writeError(w, http.StatusBadRequest, "invalid file upload")
			return
		}
		defer file.Close()
		if header.Size > MaxUploadBytes {
			writeError(w, http.StatusRequestEntityTooLarge, "image must be 5 MB or smaller")
			return
		}

		// Sniff the real type from the first 512 bytes.
		head := make([]byte, 512)
		n, err := io.ReadFull(file, head)
		if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) {
			writeError(w, http.StatusBadRequest, "invalid file upload")
			return
		}
		contentType := http.DetectContentType(head[:n])
		ext, ok := allowedImageTypes[contentType]
		if !ok {
			writeError(w, http.StatusUnsupportedMediaType, "only JPEG, PNG, GIF or WebP images are allowed")
			return
		}

		if err := os.MkdirAll(uploadDir, 0o755); err != nil {
			log.Error().Err(err).Msg("upload: cannot create upload directory")
			writeError(w, http.StatusInternalServerError, "could not save the image")
			return
		}
		name, err := randomName()
		if err != nil {
			writeError(w, http.StatusInternalServerError, "could not save the image")
			return
		}
		filename := name + ext
		fullPath := filepath.Join(uploadDir, filename)

		// O_EXCL: never overwrite an existing file.
		dst, err := os.OpenFile(fullPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if err != nil {
			log.Error().Err(err).Msg("upload: cannot create file")
			writeError(w, http.StatusInternalServerError, "could not save the image")
			return
		}
		_, err = io.Copy(dst, io.MultiReader(strings.NewReader(string(head[:n])), file))
		closeErr := dst.Close()
		if err != nil || closeErr != nil {
			os.Remove(fullPath)
			var tooBig *http.MaxBytesError
			if errors.As(err, &tooBig) {
				writeError(w, http.StatusRequestEntityTooLarge, "image must be 5 MB or smaller")
				return
			}
			log.Error().Err(err).Msg("upload: cannot write file")
			writeError(w, http.StatusInternalServerError, "could not save the image")
			return
		}

		if ledger != nil {
			written := int64(n)
			if fi, err := os.Stat(fullPath); err == nil {
				written = fi.Size()
			}
			if err := ledger.Record(r.Context(), user.UserID, filename, written); err != nil {
				os.Remove(fullPath)
				if errors.Is(err, ErrQuotaExceeded) {
					writeError(w, http.StatusInsufficientStorage,
						"you have reached your image limit; delete products you no longer need and try again")
					return
				}
				log.Error().Err(err).Msg("upload: could not record upload")
				writeError(w, http.StatusInternalServerError, "could not save the image")
				return
			}
		}

		log.Info().Str("user_id", user.UserID).Str("file", filename).Str("type", contentType).Int64("bytes", header.Size).Msg("image uploaded")
		writeJSON(w, http.StatusCreated, map[string]string{"url": baseURL + "/uploads/" + filename})
	}
}

// NewFileServer serves uploaded images safely:
//   - directory listings are disabled, so nobody can enumerate every upload
//   - X-Content-Type-Options: nosniff stops browsers guessing a different type
//   - a sandboxing Content-Security-Policy means that even a file that
//     slipped through can never run scripts in the site's origin
func NewFileServer() http.Handler {
	fs := http.StripPrefix("/uploads/", http.FileServer(http.Dir(uploadDir)))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/uploads/" || strings.HasSuffix(r.URL.Path, "/") {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; img-src 'self'; style-src 'unsafe-inline'; sandbox")
		w.Header().Set("Cache-Control", "public, max-age=86400")
		fs.ServeHTTP(w, r)
	})
}

// uploadedName matches the names this handler gives files: 32 random hex
// characters plus one of the allowed image extensions.
var uploadedName = regexp.MustCompile(`^[0-9a-f]{32}\.(jpg|png|gif|webp)$`)

// IsUploadedImageURL reports whether url points to an image this server
// stored, under baseURL + "/uploads/". Product images must be one of ours:
// an outside link would let a seller load tracking pixels or unsafe content
// into every customer's browser.
func IsUploadedImageURL(baseURL, url string) bool {
	prefix := strings.TrimRight(baseURL, "/") + "/uploads/"
	name, ok := strings.CutPrefix(url, prefix)
	return ok && uploadedName.MatchString(name)
}

package storage

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Blobs is where uploaded image files live. Names are always ones this
// package generated (see uploadedName); callers check that before use.
type Blobs interface {
	// Put stores a new file. It never overwrites: an existing name is an error.
	Put(ctx context.Context, name, contentType string, data []byte) error
	// Delete removes a file; a missing file is not an error.
	Delete(ctx context.Context, name string) error
	// Serve writes the file to w, or a 404 if there is none.
	Serve(w http.ResponseWriter, r *http.Request, name string)
}

// ErrBlobExists is returned by Put when the name is taken.
var ErrBlobExists = errors.New("file already exists")

// DiskBlobs keeps files in a local directory. Simple, but only one API
// server can use it: another server would not see the files.
type DiskBlobs struct{ Dir string }

func (d DiskBlobs) Put(_ context.Context, name, _ string, data []byte) error {
	if err := os.MkdirAll(d.Dir, 0o755); err != nil {
		return err
	}
	// O_EXCL: never overwrite an existing file.
	f, err := os.OpenFile(filepath.Join(d.Dir, name), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if errors.Is(err, os.ErrExist) {
		return ErrBlobExists
	}
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		os.Remove(f.Name())
	}
	return err
}

func (d DiskBlobs) Delete(_ context.Context, name string) error {
	err := os.Remove(filepath.Join(d.Dir, name))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

func (d DiskBlobs) Serve(w http.ResponseWriter, r *http.Request, name string) {
	http.ServeFile(w, r, filepath.Join(d.Dir, name))
}

// PGBlobs keeps files in Postgres, so every API server sees every upload
// and the database backup includes the images. Images are capped at
// MaxUploadBytes and each seller at MaxUploadBytesPerOwner, which keeps the
// table a reasonable size; at large scale an object store (S3 and the like)
// would implement this same interface.
type PGBlobs struct{ DB *pgxpool.Pool }

func (p PGBlobs) Put(ctx context.Context, name, contentType string, data []byte) error {
	_, err := p.DB.Exec(ctx,
		`INSERT INTO upload_blobs (name, content_type, data) VALUES ($1, $2, $3)`, name, contentType, data)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return ErrBlobExists
	}
	return err
}

func (p PGBlobs) Delete(ctx context.Context, name string) error {
	_, err := p.DB.Exec(ctx, `DELETE FROM upload_blobs WHERE name = $1`, name)
	return err
}

func (p PGBlobs) Serve(w http.ResponseWriter, r *http.Request, name string) {
	var contentType string
	var data []byte
	var created time.Time
	err := p.DB.QueryRow(r.Context(),
		`SELECT content_type, data, created_at FROM upload_blobs WHERE name = $1`, name,
	).Scan(&contentType, &data, &created)
	if errors.Is(err, pgx.ErrNoRows) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		http.Error(w, "could not load the image", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", contentType)
	// ServeContent handles Range, If-Modified-Since and HEAD like a file server.
	http.ServeContent(w, r, name, created, bytes.NewReader(data))
}

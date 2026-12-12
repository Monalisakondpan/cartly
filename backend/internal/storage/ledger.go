package storage

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/rs/zerolog/log"
)

// Per-seller upload limits. Without them one seller could fill the disk.
const (
	MaxUploadsPerOwner     = 300
	MaxUploadBytesPerOwner = 500 << 20 // 500 MB
	// UploadGracePeriod keeps a new image that no product uses yet (the
	// seller may still be filling in the form) before it can be removed.
	UploadGracePeriod = 24 * time.Hour
)

// ErrQuotaExceeded means the seller has reached an upload limit.
var ErrQuotaExceeded = errors.New("upload limit reached")

// Ledger records uploads and enforces the per-seller limits.
type Ledger interface {
	Record(ctx context.Context, ownerID, filename string, bytes int64) error
}

// PGLedger keeps the ledger in the uploads table.
type PGLedger struct{ DB *pgxpool.Pool }

// Record stores an upload, or returns ErrQuotaExceeded if it would take the
// seller over a limit. A per-seller advisory lock makes the check and the
// insert one step, so parallel uploads can't slip past the limit together.
func (l *PGLedger) Record(ctx context.Context, ownerID, filename string, bytes int64) error {
	owner, err := strconv.ParseInt(ownerID, 10, 64)
	if err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, l.DB, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('uploads'), $1::int)`, owner); err != nil {
			return err
		}
		var count, total int64
		if err := tx.QueryRow(ctx,
			`SELECT COUNT(*), COALESCE(SUM(bytes), 0) FROM uploads WHERE owner_id = $1`, owner,
		).Scan(&count, &total); err != nil {
			return err
		}
		if count+1 > MaxUploadsPerOwner || total+bytes > MaxUploadBytesPerOwner {
			return ErrQuotaExceeded
		}
		_, err := tx.Exec(ctx, `INSERT INTO uploads (filename, owner_id, bytes) VALUES ($1, $2, $3)`, filename, owner, bytes)
		return err
	})
}

// Sweep deletes uploaded images that no product uses and that are older
// than grace: images of deleted products and stores, and uploads that were
// never saved to a product. Archived products still use theirs, so order
// history keeps its pictures. Files not in the ledger (uploaded before it
// existed) are never touched.
func (l *PGLedger) Sweep(ctx context.Context, dir string, grace time.Duration) (int, error) {
	rows, err := l.DB.Query(ctx,
		`SELECT filename FROM uploads WHERE created_at < NOW() - $1 * INTERVAL '1 second'
		 ORDER BY created_at LIMIT 500`, grace.Seconds())
	if err != nil {
		return 0, err
	}
	candidates, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return 0, err
	}
	removed := 0
	for _, name := range candidates {
		if !uploadedName.MatchString(name) {
			continue // never build a path from anything unexpected
		}
		// Delete the row only if still unused; the check and the delete are
		// one statement, so a product saved meanwhile keeps its image.
		tag, err := l.DB.Exec(ctx,
			`DELETE FROM uploads u WHERE u.filename = $1
			 AND NOT EXISTS (SELECT 1 FROM products p WHERE p.image_url LIKE '%/uploads/' || u.filename)`, name)
		if err != nil {
			return removed, err
		}
		if tag.RowsAffected() == 0 {
			continue // in use
		}
		if err := os.Remove(filepath.Join(dir, name)); err != nil && !errors.Is(err, os.ErrNotExist) {
			log.Error().Err(err).Str("file", name).Msg("upload sweep: could not delete file")
			continue
		}
		removed++
	}
	return removed, nil
}

// RunJanitor sweeps every interval until ctx ends.
func (l *PGLedger) RunJanitor(ctx context.Context, interval time.Duration) {
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		if n, err := l.Sweep(ctx, uploadDir, UploadGracePeriod); err != nil {
			log.Error().Err(err).Msg("upload sweep failed")
		} else if n > 0 {
			log.Info().Int("removed", n).Msg("unused uploaded images removed")
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

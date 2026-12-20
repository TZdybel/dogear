package server

import (
	"context"
	"log/slog"
	"time"

	"github.com/TZdybel/dogear/internal/store"
)

// CleanUp deletes for good the recipes and links whose time in the trash is
// over, and pictures that no recipe or draft uses. A picture stays for a day, because it may
// belong to a form that is still open.
func CleanUp(ctx context.Context, st *store.Store, pictures interface {
	Sweep(used []string, before time.Time) (int, error)
}, now time.Time, logger *slog.Logger) {
	recipes, err := st.PurgeTrash(ctx, now.AddDate(0, 0, -store.TrashDays))
	if err != nil {
		logger.Error("cleaning up", "err", err)
		return
	}
	links, err := st.PurgeImports(ctx, now.AddDate(0, 0, -store.TrashDays))
	if err != nil {
		logger.Error("cleaning up", "err", err)
		return
	}
	if _, err := st.PurgeFoods(ctx, now.AddDate(0, 0, -store.TrashDays)); err != nil {
		logger.Error("cleaning up", "err", err)
	}
	if _, err := st.PurgeNameForms(ctx, now.Add(-store.FormsRetry)); err != nil {
		logger.Error("cleaning up", "err", err)
	}
	covers, err := st.Covers(ctx)
	if err != nil {
		logger.Error("cleaning up", "err", err)
		return // without the full list, pictures in use could be deleted
	}
	files, err := pictures.Sweep(covers, now.AddDate(0, 0, -1))
	if err != nil {
		logger.Error("cleaning up pictures", "err", err)
	}
	if recipes > 0 || links > 0 || files > 0 {
		logger.Info("cleaned up", "recipes", recipes, "links", links, "picture_files", files)
	}
}

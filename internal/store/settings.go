package store

import (
	"context"
	"fmt"

	"github.com/TZdybel/dogear/internal/store/db"
)

// Settings returns the stored settings. Package settings knows what they mean.
func (s *Store) Settings(ctx context.Context) (map[string]string, error) {
	rows, err := s.queries.ListSettings(ctx)
	if err != nil {
		return nil, fmt.Errorf("listing settings: %w", err)
	}
	out := make(map[string]string, len(rows))
	for _, r := range rows {
		out[r.Key] = r.Value
	}
	return out, nil
}

// SaveSettings stores some settings, all of them or none.
func (s *Store) SaveSettings(ctx context.Context, values map[string]string) error {
	err := s.inTx(ctx, func(q *db.Queries) error {
		for k, v := range values {
			if err := q.SaveSetting(ctx, db.SaveSettingParams{Key: k, Value: v}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("saving settings: %w", err)
	}
	return nil
}

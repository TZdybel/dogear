package main

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

// TestEveryHour: a crash is noted, and an hour later the work goes on.
func TestEveryHour(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var log bytes.Buffer
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		done := 0
		go everyHour(ctx, slog.New(slog.NewTextHandler(&log, nil)), func() {
			if done++; done == 1 {
				panic("broken")
			}
		})
		time.Sleep(2*time.Hour + time.Minute)
		cancel()
		synctest.Wait()
		if done != 3 || !strings.Contains(log.String(), "broken") {
			t.Errorf("done %d times, log %q", done, log.String())
		}
	})
}

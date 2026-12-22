package tlsserve

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"testing"

	"github.com/mholt/acmez/v3/acme"
)

type noted struct {
	name string
	did  *[]string
}

func (n noted) Present(context.Context, acme.Challenge) error { return n.note("present") }
func (n noted) Wait(context.Context, acme.Challenge) error    { return n.note("wait") }
func (n noted) CleanUp(context.Context, acme.Challenge) error { return n.note("clean") }

func (n noted) note(what string) error {
	*n.did = append(*n.did, n.name+" "+what)
	return nil
}

// TestSolver: public DNS servers are asked only if the network's own one can't
// help, and one certificate is dealt with in one way.
func TestSolver(t *testing.T) {
	var did []string
	var broken error
	s := &solver{
		own: noted{"own", &did}, public: noted{"public", &did}, logger: slog.New(slog.DiscardHandler),
		check: func(context.Context) error { return broken },
	}
	for _, c := range []struct {
		broken error
		want   []string
	}{
		{nil, []string{"own present", "own wait", "own clean"}},
		{errors.New("no start of authority"), []string{"public present", "public wait", "public clean"}},
		{nil, []string{"own present", "own wait", "own clean"}},
	} {
		did, broken = nil, c.broken
		err := s.Present(t.Context(), acme.Challenge{})
		broken = nil // the answer may change meanwhile
		if err := errors.Join(err, s.Wait(t.Context(), acme.Challenge{}), s.CleanUp(t.Context(), acme.Challenge{})); err != nil {
			t.Error(err)
		}
		if !slices.Equal(did, c.want) {
			t.Errorf("got %q, want %q", did, c.want)
		}
	}
}

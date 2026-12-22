package tlsserve

import (
	"context"
	"log/slog"
	"sync/atomic"
	"time"

	"github.com/caddyserver/certmagic"
	"github.com/mholt/acmez/v3"
	"github.com/mholt/acmez/v3/acme"
	"go.uber.org/zap"
)

// publicDNS is asked if the network's own DNS server can't help.
var publicDNS = []string{"1.1.1.1", "8.8.8.8"}

// steps are what certmagic.DNS01Solver does for a certificate.
type steps interface {
	acmez.Solver
	acmez.Waiter
}

// solver proves control of the domain through a TXT record. For that it has to
// find out which part of the name is the zone, but some DNS servers answer
// only questions about addresses, such as those in home routers and in Docker on
// a Mac. It then asks public ones.
type solver struct {
	own, public steps
	// check asks the network's own DNS server for the zone.
	check  func(context.Context) error
	logger *slog.Logger
	used   atomic.Pointer[steps] // by the last Present
}

func newSolver(opts Options, zl *zap.Logger) *solver {
	with := func(resolvers []string, delay time.Duration) steps {
		return &certmagic.DNS01Solver{DNSManager: certmagic.DNSManager{
			DNSProvider: opts.DNS.provider, Resolvers: resolvers, PropagationDelay: delay, Logger: zl,
		}}
	}
	return &solver{
		own: with(nil, 0),
		// Public servers remember for minutes that a record wasn't there, so
		// they are not asked too early.
		public: with(publicDNS, 10*time.Second),
		check: func(ctx context.Context) error {
			_, err := certmagic.FindZoneByFQDN(ctx, zl, opts.Domain, certmagic.RecursiveNameservers(nil))
			return err
		},
		logger: opts.Logger,
	}
}

func (s *solver) Present(ctx context.Context, c acme.Challenge) error {
	use := s.own
	if err := s.check(ctx); err != nil && ctx.Err() == nil {
		s.logger.Info("this network's DNS server can't tell who manages the domain, so public ones are asked", "servers", publicDNS)
		use = s.public
	}
	s.used.Store(&use)
	return use.Present(ctx, c)
}

func (s *solver) Wait(ctx context.Context, c acme.Challenge) error {
	return (*s.used.Load()).Wait(ctx, c)
}

func (s *solver) CleanUp(ctx context.Context, c acme.Challenge) error {
	return (*s.used.Load()).CleanUp(ctx, c)
}

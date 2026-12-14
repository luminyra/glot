package glot

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"slices"
	"sync"
	"sync/atomic"
	"time"
)

// Reloader holds a bundle that can be loaded again while the program runs. A
// reload replaces it as a whole, only when every file loads; until then the
// last good bundle serves. It is safe for concurrent use.
type Reloader struct {
	opts     Options
	sources  []fs.FS
	current  atomic.Pointer[Bundle]
	missing  *reporter  // shared by the bundles, so a reload does not report again
	mu       sync.Mutex // serializes reloads
	running  atomic.Bool
	debounce time.Duration
}

// NewReloader loads the sources as [Load] does and keeps them for reloads.
func NewReloader(opts Options, sources ...fs.FS) (*Reloader, error) {
	r := &Reloader{opts: opts, sources: slices.Clone(sources), debounce: 100 * time.Millisecond}
	b, err := Load(opts, r.sources...)
	if err != nil {
		return nil, err
	}
	r.missing = b.fallback.missing
	r.current.Store(b)
	return r, nil
}

// Bundle returns the current bundle. Read it once per unit of work, such as
// a request or an email, so that the work sees one version of the messages.
func (r *Reloader) Bundle() *Bundle { return r.current.Load() }

// For is [Bundle.For] on the current bundle.
func (r *Reloader) For(acceptLanguage ...string) *Localizer {
	return r.Bundle().For(acceptLanguage...)
}

// Translate is [Bundle.Translate] on the current bundle.
func (r *Reloader) Translate(acceptLanguage, key string, params map[string]any) (string, bool) {
	return r.Bundle().Translate(acceptLanguage, key, params)
}

// Middleware is [Bundle.Middleware] with the bundle that is current when
// each request arrives.
func (r *Reloader) Middleware(next http.Handler) http.Handler {
	return localize(r.Bundle, next)
}

// Reload loads the sources again. On error it keeps the current bundle and
// returns the error.
func (r *Reloader) Reload() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	b, err := Load(r.opts, r.sources...)
	if err != nil {
		return err
	}
	for _, l := range b.localizers {
		l.missing = r.missing
	}
	r.current.Store(b)
	return nil
}

var errRunning = errors.New("glot: Run is already running")

// Run runs the triggers and reloads when one of them calls notify, until ctx
// is done; then it waits for them and returns nil. Notifications within
// 100ms of each other cause one reload. A failed reload, and a trigger that
// returns an error and so stops, are reported to Options.OnError. The
// triggers of github.com/luminyra/conf, such as conf.Poll, conf.Signal and
// conf.Every, fit as they are. Run returns an error at once if another Run is
// running.
func (r *Reloader) Run(ctx context.Context, triggers ...func(context.Context, func()) error) error {
	if !r.running.CompareAndSwap(false, true) {
		return errRunning
	}
	defer r.running.Store(false)
	kick := make(chan struct{}, 1)
	notify := func() {
		select {
		case kick <- struct{}{}:
		default:
		}
	}
	ctx, cancel := context.WithCancel(ctx)
	var wg sync.WaitGroup
	defer func() {
		cancel()
		wg.Wait()
	}()
	for _, trigger := range triggers {
		wg.Go(func() {
			if err := trigger(ctx, notify); err != nil && ctx.Err() == nil {
				r.report(err)
			}
		})
	}
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-kick:
		}
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(r.debounce):
		}
		select {
		case <-kick:
		default:
		}
		if err := r.Reload(); err != nil {
			r.report(err)
		}
	}
}

func (r *Reloader) report(err error) {
	if r.opts.OnError != nil {
		r.opts.OnError(err)
		return
	}
	slog.Default().Warn("glot: reload", "error", err)
}

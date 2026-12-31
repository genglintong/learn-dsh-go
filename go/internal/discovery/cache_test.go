package discovery

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

func cached(id string) *Listing { return &Listing{Entries: []Entry{{ID: id}}} }
func TestRefresh(t *testing.T) {
	t.Run("lifetime", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			ctx := context.Background()
			settings := Settings{"https://shop.invalid/models", time.Second, time.Minute}
			type pending struct {
				ctx    context.Context
				finish chan string
			}
			requests := make(chan pending, 10)
			var events, warnings atomic.Int32
			var now atomic.Int64
			var access = Headers{"mode": "first"}
			c := NewCache(Dependencies{
				Credential: func(context.Context, string) (Headers, error) { return access, nil },
				Now:        func() time.Time { return time.UnixMilli(now.Load()) },
				Changed:    func() { events.Add(1) }, Warn: func() { warnings.Add(1) },
				Load: func(call context.Context, _ string, _ Headers) (*Listing, error) {
					p := pending{call, make(chan string, 1)}
					requests <- p
					v := <-p.finish
					if v == "" {
						return nil, errors.New("offline")
					}
					return cached(v), nil
				}})
			type result struct {
				view View
				err  error
			}
			async := func(signal context.Context) <-chan result {
				ch := make(chan result, 1)
				go func() { v, e := c.View(signal, settings); ch <- result{v, e} }()
				return ch
			}
			get := func() View {
				v, e := c.View(ctx, settings)
				if e != nil {
					t.Fatal("lookup")
				}
				return v
			}
			check := func(view View, id string) {
				if view.Listing == nil || view.Listing.Entries[0].ID != id {
					t.Fatal("wrong view", id)
				}
			}
			wait, abort := context.WithCancel(ctx)
			first, joined := async(wait), async(ctx)
			synctest.Wait()
			if len(requests) != 1 {
				t.Fatal("cold load not shared")
			}
			request := <-requests
			abort()
			synctest.Wait()
			if (<-first).err != context.Canceled || request.ctx.Err() != nil {
				t.Fatal("cancelling a waiter cancelled the shared load")
			}
			request.finish <- "first"
			synctest.Wait()
			check((<-joined).view, "first")
			mutated := get()
			mutated.Listing.Entries[0].ID = "mutated"
			check(get(), "first")
			next := func() pending {
				now.Add(settings.MaxAge.Milliseconds())
				check(get(), "first")
				check(get(), "first")
				synctest.Wait()
				if len(requests) != 1 {
					t.Fatal("background load not shared")
				}
				return <-requests
			}
			for range 2 {
				next().finish <- ""
				synctest.Wait()
				if warnings.Load() != 1 {
					t.Fatal("one diagnostic for a failure streak")
				}
			}
			next().finish <- "first"
			synctest.Wait()
			if events.Load() != 1 {
				t.Fatal("unchanged view published")
			}
			late := next()
			access = Headers{"mode": "second"}
			second := async(ctx)
			synctest.Wait()
			if late.ctx.Err() == nil || c.Current().Listing != nil {
				t.Fatal("scope switch")
			}
			(<-requests).finish <- "second"
			synctest.Wait()
			check((<-second).view, "second")
			late.finish <- "late"
			synctest.Wait()
			check(c.Current(), "second")
			if events.Load() != 2 {
				t.Fatal("stale result leaked")
			}
			access = nil
			if get().Authenticated || c.Current().Listing != nil {
				t.Fatal("logged out")
			}
			access = Headers{"mode": "third"}
			cold := async(ctx)
			(<-requests).finish <- ""
			synctest.Wait()
			if (<-cold).view.Listing != nil || !get().Authenticated || len(requests) != 0 || warnings.Load() != 2 {
				t.Fatal("negative caching")
			}
			c.Invalidate()
			retry := async(ctx)
			(<-requests).finish <- "retry"
			synctest.Wait()
			check((<-retry).view, "retry")
			settings.MaxAge = 0
			check(get(), "retry")
			last := <-requests
			done := make(chan struct{})
			go func() { c.Close(); close(done) }()
			synctest.Wait()
			if last.ctx.Err() == nil {
				t.Fatal("closing did not abort inflight request")
			}
			last.finish <- "late"
			<-done
			check(c.Current(), "retry")
		})
	})
	t.Run("idle", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			opts := Settings{"https://shop.invalid/models", time.Second, 10 * time.Second}
			var hits, events atomic.Int32
			var signed atomic.Bool
			signed.Store(true)
			c := NewCache(Dependencies{
				Credential: func(context.Context, string) (Headers, error) {
					if signed.Load() {
						return Headers{"mode": "entry"}, nil
					}
					return nil, nil
				},
				Changed: func() { events.Add(1) },
				Load:    func(context.Context, string, Headers) (*Listing, error) { hits.Add(1); return cached("same"), nil },
			})
			defer c.Close()
			_, e := c.View(t.Context(), opts)
			if e != nil {
				t.Fatal(e)
			}
			synctest.Wait()
			time.Sleep(opts.MaxAge)
			synctest.Wait()
			if hits.Load() != 2 || events.Load() != 1 {
				t.Fatal("idle refresh", hits.Load(), events.Load())
			}
			signed.Store(false)
			time.Sleep(opts.MaxAge)
			synctest.Wait()
			if c.Current().Authenticated || events.Load() != 2 {
				t.Fatal("sign-out during idle refresh was not announced")
			}
		})
	})
}

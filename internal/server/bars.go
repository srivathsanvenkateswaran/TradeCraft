package server

// The bar store (internal/barstore) in the data folder, behind the charts' chains, and its background fill.

import (
	"log"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"tradecraft/internal/barstore"
	"tradecraft/internal/instance"
	"tradecraft/internal/keys"
	"tradecraft/internal/providers"
	"tradecraft/internal/state"
	"tradecraft/internal/store"
)

// OpenBars opens the bar store in cacheDir's bars (paths.Home.CacheDir) for Config.Bars, nil when it can't be.
// A store that an earlier version kept in store.DataDir's cache/bars is moved there first, once. It changes
// the store only while w holds the folder's lock, which the caller has taken. Stop closes it.
func OpenBars(w *instance.Writer, cacheDir string) *barstore.Store {
	if !w.Held() {
		return nil
	}
	dir := filepath.Join(cacheDir, "bars")
	if moved, err := barstore.Adopt(filepath.Join(store.DataDir, "cache", "bars"), dir); err != nil {
		log.Printf("couldn't move the bar store to %s, so it starts there anew: %v", dir, err)
	} else if moved {
		log.Printf("moved the bar store to %s", dir)
	}
	b, err := barstore.Open(dir, barstore.DefaultCap, w.Held)
	if err != nil {
		log.Printf("couldn't open the bar store, so charts ask their sources for all their bars: %v", err)
		return nil
	}
	return b
}

// barsRun is the store's work in the background while the server runs.
type barsRun struct {
	mu     sync.Mutex
	filler *barstore.Filler
	stop   chan struct{}
	ready  chan struct{} // closed once the start's look through the folder is done (tests wait for it)
	done   sync.WaitGroup
}

// evictEvery is how often the store looks through its whole folder for the size cap and the months that are over.
const evictEvery = 24 * time.Hour

// startBars puts the store behind the chains and starts its fill and its daily look through the folder.
func (s *Server) startBars() {
	b := s.cfg.Bars
	if b == nil {
		return
	}
	providers.SetStore(b)
	providers.SetDailyStore(providers.StoredDaily{}) // the screener's technical columns
	s.bars.stop, s.bars.ready = make(chan struct{}), make(chan struct{})
	s.refill()
	providers.OnFillKeyChanged(func() { go s.refill() })
	s.bars.done.Go(func() {
		forgetUnkeyed(b, s.cfg.Keys)
		for first := true; ; first = false {
			if err := b.Evict(); err != nil {
				log.Printf("the bar store couldn't keep to its size: %v", err)
			}
			if first {
				close(s.bars.ready)
			}
			select {
			case <-s.bars.stop:
				return
			case <-time.After(evictEvery):
			}
		}
	})
	s.OnHealth(func(h map[string]any) {
		bars := map[string]any{"size": b.Size(), "fill": []barstore.FillProgress(nil)}
		s.bars.mu.Lock()
		if f := s.bars.filler; f != nil {
			bars["fill"] = f.Progress()
		}
		s.bars.mu.Unlock()
		h["bars"] = bars
	})
}

// refill starts the fill again with the sources whose keys are set now.
func (s *Server) refill() {
	s.bars.mu.Lock()
	defer s.bars.mu.Unlock()
	if s.bars.stop == nil {
		return
	}
	select {
	case <-s.bars.stop:
		return // stopping
	default:
	}
	if s.bars.filler != nil {
		s.bars.filler.Stop()
		s.bars.filler = nil
	}
	providers.SetFiller(nil)
	if sources := providers.BackgroundSources(); len(sources) > 0 {
		s.bars.filler = barstore.NewFiller(s.cfg.Bars, sources)
		s.bars.filler.Start()
		providers.SetFiller(s.bars.filler)
	}
}

// stopBars ends the fill, keeps what is on its way and closes the store, while the folder is still locked.
func (s *Server) stopBars() {
	b := s.cfg.Bars
	if b == nil || s.bars.stop == nil {
		return
	}
	providers.OnFillKeyChanged(nil)
	s.bars.mu.Lock()
	select {
	case <-s.bars.stop:
		s.bars.mu.Unlock()
		return
	default:
	}
	close(s.bars.stop)
	if s.bars.filler != nil {
		s.bars.filler.Stop()
		s.bars.filler = nil
	}
	s.bars.mu.Unlock()
	providers.SetFiller(nil)
	providers.SetDailyStore(nil)
	s.bars.done.Wait()
	providers.SetStore(nil) // after the answers on their way are kept
	if err := b.Close(); err != nil {
		log.Printf("couldn't close the bar store: %v", err)
	}
}

// forgetUnkeyed deletes what the store has of sources that take a key and have none: a removal that couldn't
// delete everything, as Windows refuses to delete a file another process reads, is finished at the next start.
//
// A key that k still records is kept, whatever the keychain says: at a start it may answer late, which reads
// as no key. A key that was removed is no longer recorded.
func forgetUnkeyed(b *barstore.Store, k *keys.Keys) {
	var recorded []string
	if k != nil {
		recorded = k.Providers()
	}
	for _, p := range providers.All() {
		id := p.ID()
		if slices.Contains(recorded, id) || id == "massive" && slices.Contains(recorded, "polygon") {
			continue
		}
		if p.Fields() == nil || providers.KeyStateOf(p).State != providers.StateNotSet || !b.Has(id) {
			continue
		}
		if err := b.Forget(p.ID()); err != nil {
			log.Printf("couldn't delete the bars %s fetched with the key that was removed: %v", providers.Declared(p).Name, err)
		}
	}
}

// capBars keeps the bar store to the size the state's settings give it (settings.barStoreGB, which
// Settings › Data writes), barstore.DefaultCap without one.
func (s *Server) capBars() {
	if s.cfg.Bars == nil || s.state == nil {
		return
	}
	s.state.View(func(st *state.State) { s.cfg.Bars.SetCap(state.BarStoreBytes(st, barstore.DefaultCap)) })
}

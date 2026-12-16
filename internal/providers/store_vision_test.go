package providers

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"tradecraft/internal/barstore"
)

// visionFiles answers data.binance.vision's monthly klines of the hourly fake symbol that binanceKlines has
// (a bar every hour from born, prices 1, 2, 0.5 and 1.5), with their checksums; other hosts go to rest.
func visionFiles(t *testing.T, born int64, rest func(*http.Request) (*http.Response, error)) func(*http.Request) (*http.Response, error) {
	return func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != "data.binance.vision" {
			return rest(r)
		}
		name := r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:]
		zipName := strings.TrimSuffix(name, ".CHECKSUM")
		parts := strings.Split(strings.TrimSuffix(zipName, ".zip"), "-") // XUSDT 1h 2024 01
		month, err := time.Parse("2006-01", parts[2]+"-"+parts[3])
		if err != nil {
			return status(r, 404, "no"), nil
		}
		var csv strings.Builder
		for at := max(born, month.Unix()); at < month.AddDate(0, 1, 0).Unix(); at += hour {
			fmt.Fprintf(&csv, "%d,1,2,0.5,1.5,10,%d,0,0,0,0,0\n", at*1000, at*1000+hour*1000-1)
		}
		var b bytes.Buffer
		z := zip.NewWriter(&b)
		w, _ := z.Create(strings.TrimSuffix(zipName, ".zip") + ".csv")
		w.Write([]byte(csv.String()))
		z.Close()
		if strings.HasSuffix(name, ".CHECKSUM") {
			sum := sha256.Sum256(b.Bytes())
			return status(r, 200, hex.EncodeToString(sum[:])+"  "+zipName), nil
		}
		return status(r, 200, b.String()), nil
	}
}

func init() { visionPause = 10 * time.Millisecond }

// freshLimiter gives the test a limiter that no earlier test has spent.
func freshLimiter(t *testing.T) {
	old := ActiveLimiter()
	SetLimiter(NewLimiter(nil))
	t.Cleanup(func() { SetLimiter(old) })
}

func TestVisionBarsAreStoredApart(t *testing.T) {
	freshBinance(t)
	freshLimiter(t)
	resetState()
	st := withBarStore(t, nil)
	born := int64(1546300800) // 1 Jan 2019
	setHandler(visionFiles(t, born, binanceKlines(born, hour)))
	s := sym("BINANCE", "XUSDT")
	end := time.Date(2020, 6, 1, 0, 0, 0, 0, time.UTC).Unix()
	// The first page before a time long ago comes from Binance, and asks Vision for its months.
	first := chartOf(t, s, "1h", 1000, end)
	FlushStore()
	if f := stored(t, st, barstore.Key{Source: barstore.VisionSource, Symbol: "XUSDT", Interval: "1h"}); len(f.Bars) < 1000 {
		t.Fatalf("Vision's months weren't kept: %d bars", len(f.Bars))
	}
	if !slicesHas(requestsTo("data.binance.vision"), "XUSDT-1h-2020-05.zip") {
		t.Fatalf("Vision asked for %v", requestsTo("data.binance.vision"))
	}
	// Vision's bars are under binance-vision only.
	if f := stored(t, st, barstore.Key{Source: "binance", Symbol: "XUSDT", Interval: "1h"}); len(f.Bars) > 1001 {
		t.Fatalf("%d bars under binance, more than Binance sent", len(f.Bars))
	}
	// A page before what Binance's answer kept is read from Vision's months, and asks nothing.
	resetCalls()
	older := end - 1500*hour
	page := chartOf(t, s, "1h", 500, older)
	if asked := callList(); len(asked) != 0 {
		t.Fatalf("a page Vision has asked upstream: %v", asked[0].url)
	}
	SetStore(nil)
	want := chartOf(t, s, "1h", 500, older)
	SetStore(st)
	sameBars(t, "a page from Vision's months", page.Candles, want.Candles)
	_ = first
}

func slicesHas(urls []string, part string) bool {
	for _, u := range urls {
		if strings.Contains(u, part) {
			return true
		}
	}
	return false
}

// Taking the store away (the server's Stop) doesn't wait for the months queued for Vision.
func TestStopDoesNotWaitForVision(t *testing.T) {
	freshBinance(t)
	resetState()
	withBarStore(t, nil)
	born := int64(1546300800)
	vf := visionFiles(t, born, binanceKlines(born, hour))
	setHandler(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host == "data.binance.vision" {
			select { // a slow download
			case <-time.After(300 * time.Millisecond):
			case <-r.Context().Done():
				return nil, r.Context().Err()
			}
		}
		return vf(r)
	})
	s := sym("BINANCE", "XUSDT")
	end := time.Date(2022, 6, 1, 0, 0, 0, 0, time.UTC).Unix()
	for i := range 4 {
		chartOf(t, s, "1h", 1000, end-int64(i)*1000*hour*3/2)
	}
	start := time.Now()
	SetStore(nil)
	if d := time.Since(start); d > time.Second {
		t.Fatalf("taking the store away waited %v for Vision's queue", d)
	}
}

// Vision's downloads wait on a limiter of their own, and only so many months wait for one.
func TestVisionIsAskedGently(t *testing.T) {
	if got := sourceFor(t.Context(), "data.binance.vision"); got != "binance-vision" {
		t.Fatalf("data.binance.vision's requests wait on %q", got)
	}
	resetState()
	withBarStore(t, nil)
	setHandler(func(r *http.Request) (*http.Response, error) {
		<-r.Context().Done() // no download ends while the queue fills
		return nil, r.Context().Err()
	})
	k := storeNow.Load()
	for y := 2018; y < 2026; y++ {
		for _, sym := range []string{"AUSDT", "BUSDT", "CUSDT", "DUSDT"} {
			k.vision(sym, "1m", time.Date(y, 1, 1, 0, 0, 0, 0, time.UTC).Unix(), time.Date(y, 6, 1, 0, 0, 0, 0, time.UTC).Unix())
		}
	}
	k.mu.Lock()
	queued := len(k.visionQueue)
	k.mu.Unlock()
	if queued > visionQueued {
		t.Fatalf("%d months queued, past the cap of %d", queued, visionQueued)
	}
}

// A month whose download was turned away for more urgent requests is asked again later.
func TestABusyVisionMonthIsAskedAgain(t *testing.T) {
	freshLimiter(t)
	resetState()
	withBarStore(t, nil)
	born := int64(1546300800)
	setHandler(visionFiles(t, born, binanceKlines(born, hour)))
	for ActiveLimiter().available("binance-vision") >= 1 { // a chart's requests have the limit's tokens
		if err := ActiveLimiter().Wait(t.Context(), "binance-vision", 1); err != nil {
			t.Fatal(err)
		}
	}
	k := storeNow.Load()
	from, to := time.Date(2021, 3, 1, 0, 0, 0, 0, time.UTC).Unix(), time.Date(2021, 3, 20, 0, 0, 0, 0, time.UTC).Unix()
	k.vision("XUSDT", "1h", from, to)
	FlushStore()
	k.mu.Lock()
	seen := len(k.visionSeen)
	k.mu.Unlock()
	if seen != 0 {
		t.Fatalf("%d months turned away are marked as asked, and won't be asked again", seen)
	}
}

package server

import "testing"

// From the input price follow the others, as the provider sets them.
func TestPriceFromSettings(t *testing.T) {
	for _, c := range []struct {
		cfg  Config
		want Price
	}{
		{Config{USDIn: 10, USDOut: 50}, Price{In: 10, Out: 50, CacheWrite: 12.5, CacheWrite1h: 20, CacheRead: 1}},
		{Config{USDIn: 10, USDOut: 50, Prices: map[string]Price{"m": {In: 1, Out: 2, CacheWrite: 3, CacheWrite1h: 4, CacheRead: 5}}}, Price{In: 1, Out: 2, CacheWrite: 3, CacheWrite1h: 4, CacheRead: 5}},
	} {
		if got, ok := c.cfg.price("m"); !ok || got != c.want {
			t.Errorf("%+v, want %+v", got, c.want)
		}
	}
	if _, ok := (&Config{Prices: map[string]Price{"m": {In: 1, Out: 2, CacheWrite: 3, CacheRead: 5}}}).price("m"); ok {
		t.Error("a price list without the one-hour cache counts as complete")
	}
}

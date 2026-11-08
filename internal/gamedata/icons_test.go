package gamedata_test

import "testing"

func TestIconLooksUpEachItemOnce(t *testing.T) {
	c, requests := fixture(t)
	tests := []struct {
		item     int64
		want     string
		requests int32 // the first time
	}{
		{2996, "https://render.worldofwarcraft.com/forever-us/icons/56/132891.jpg", 1},
		{2589, "https://render.worldofwarcraft.com/classic1x-us/icons/56/inv_fabric_linen_01.jpg", 2},
		{9999, "", 2}, // no icon in either namespace
	}
	for _, tt := range tests {
		for i := range 2 {
			before := requests.Load()
			got, err := c.Icon(t.Context(), tt.item)
			if err != nil || got != tt.want {
				t.Errorf("Icon(%d) = %q, %v; want %q", tt.item, got, err, tt.want)
			}
			want := tt.requests
			if i > 0 {
				want = 0 // cached, the icon-less item included
			}
			if n := requests.Load() - before; n != want {
				t.Errorf("Icon(%d), call %d: %d requests, want %d", tt.item, i+1, n, want)
			}
		}
	}
}

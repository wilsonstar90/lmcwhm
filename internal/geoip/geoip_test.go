package geoip

import (
	"fmt"
	"os"
	"testing"
	"time"
)

func TestPrivate(t *testing.T) {
	d := New(t.TempDir())
	for _, ip := range []string{"127.0.0.1", "10.1.2.3", "192.168.0.9", "::1", "fe80::1", "100.64.1.1", "::ffff:172.16.0.1"} {
		if !d.Lookup(ip).Private {
			t.Errorf("%s not private", ip)
		}
	}
	if d.Lookup("8.8.8.8").Private || d.Lookup("bad").Country != "" {
		t.Error("public / invalid")
	}
}

// LMCWHM_GEOIP_DIR points at downloaded databases (country.mmdb, asn.mmdb).
func TestLookupReal(t *testing.T) {
	dir := os.Getenv("LMCWHM_GEOIP_DIR")
	if dir == "" {
		t.Skip("LMCWHM_GEOIP_DIR not set")
	}
	d := New(dir)
	i := d.Lookup("8.8.8.8")
	if i.Country != "US" || i.ASN != 15169 {
		t.Fatalf("8.8.8.8 = %+v", i)
	}
	if st := d.Status(); st.Edition == "" || !st.HasASN || st.Built == 0 {
		t.Fatalf("status = %+v", st)
	}
}

func TestLookupCacheIsBoundedAndExpires(t *testing.T) {
	d := New(t.TempDir())
	for i := range cacheMax + 100 {
		d.Lookup(fmt.Sprintf("11.%d.%d.%d", i/65536, (i/256)%256, i%256))
	}
	if got := len(d.cache); got > cacheMax {
		t.Fatalf("cache grew beyond its limit: %d", got)
	}
	d.cacheMu.Lock()
	d.cache["8.8.8.8"] = cacheEntry{info: Info{IP: "8.8.8.8", Country: "stale"}, at: time.Now().Add(-cacheTTL - time.Hour)}
	d.cacheMu.Unlock()
	if got := d.Lookup("8.8.8.8").Country; got == "stale" {
		t.Fatal("expired cache entry was returned")
	}
}

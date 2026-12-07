package world

import (
	"strings"
	"testing"
	"time"
)

func TestSeedAndContinuity(t *testing.T) {
	start := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	a := New("clear river kite", "service", start)
	b := New("clear river kite", "service", start.Add(time.Hour))
	if a.Affected != b.Affected || b.Onset.Sub(a.Onset) != time.Hour || a.Sessions != b.Sessions || a.CardMetric != b.CardMetric || a.CardLabel != b.CardLabel {
		t.Fatal("key did not reproduce relative world")
	}
	m := map[string]string{"__name__": "shop_http_requests_total", "job": a.Affected, "instance": a.Affected + "-1", "code": "500"}
	if a.Value(m, start) <= a.Value(m, start.Add(-30*time.Second)) {
		t.Fatal("counter stopped at import/live seam")
	}
	if !strings.Contains(a.Prometheus(start), a.Affected) {
		t.Fatal("live exporter missing imported labels")
	}
	gateway := a.Counter("gateway", 1, "500", start) - a.Counter("gateway", 1, "500", start.Add(-time.Minute))
	culprit := a.Counter(a.Affected, 1, "500", start) - a.Counter(a.Affected, 1, "500", start.Add(-time.Minute))
	if gateway <= culprit {
		t.Fatal("busy decoy must have more absolute errors")
	}
}

func TestCardinalityVariesByKey(t *testing.T) {
	start := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	seen := map[string]bool{}
	for _, key := range []string{"clear river kite", "silver orbit fox", "amber meadow fox", "quiet harbor stone", "north river bridge", "bright cedar lamp"} {
		w := New(key, "cardinality", start)
		seen[w.CardMetric+"|"+w.CardLabel] = true
		if !strings.Contains(w.Prometheus(start), w.CardLabel+"=") {
			t.Fatalf("%s missing live label", key)
		}
	}
	if len(seen) < 2 {
		t.Fatal("cardinality answer did not vary")
	}
}

func TestHistogramMatchesRequestCounter(t *testing.T) {
	at := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	w := New("clear river kite", "orientation", at)
	labels := map[string]string{"job": "orders", "instance": "orders-1"}
	count := map[string]string{"__name__": "shop_http_request_duration_seconds_count", "job": labels["job"], "instance": labels["instance"]}
	infinity := map[string]string{"__name__": "shop_http_request_duration_seconds_bucket", "job": labels["job"], "instance": labels["instance"], "le": "+Inf"}
	want := w.Counter("orders", 1, "200", at) + w.Counter("orders", 1, "500", at)
	if w.Value(count, at) != want || w.Value(infinity, at) != want {
		t.Fatal("histogram count does not match request counter")
	}
	if w.Value(count, at.Add(30*time.Second)) <= w.Value(count, at) {
		t.Fatal("histogram stopped at import/live seam")
	}
	if !strings.Contains(w.Prometheus(at), "# TYPE shop_http_request_duration_seconds histogram") {
		t.Fatal("live scrape missing histogram type")
	}
}

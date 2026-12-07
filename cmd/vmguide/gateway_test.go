package main

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestVMReadAllowlist(t *testing.T) {
	cases := []struct {
		method, path string
		want         bool
	}{
		{"GET", "/vmui/", true},
		{"GET", "/prometheus/vmui/config.json", true},
		{"POST", "/prometheus/api/v1/query_range", true},
		{"GET", "/prometheus/api/v1/status/tsdb", true},
		{"GET", "/prometheus/api/v1/status/metric_names_stats", true},
		{"POST", "/api/v1/import", false},
		{"POST", "/api/v1/write", false},
		{"GET", "/internal/resetRollupResultCache", false},
		{"GET", "/api/v1/admin/tsdb/snapshot", false},
		{"POST", "/vmui/", false},
	}
	for _, tc := range cases {
		r, _ := http.NewRequest(tc.method, "http://localhost"+tc.path, nil)
		if got := allowedVMRequest(r); got != tc.want {
			t.Errorf("%s %s: got %v want %v", tc.method, tc.path, got, tc.want)
		}
	}
}
func TestEvidenceRequiresNativeAction(t *testing.T) {
	g := newGateway()
	g.run = &runState{Lesson: "service", Mode: "guided", Evidence: map[string]bool{}, Help: map[string]int{},
		Truth: &privateTruth{Affected: "payments", Onset: 1000}, Seen: map[string]time.Time{}, Actions: map[string]time.Time{}, Pending: map[string]observation{}}
	body := `{"status":"success","data":{"resultType":"matrix","result":[{"metric":{"job":"payments"},"values":[[400,"0.006"],[500,"0.006"],[1400,"0.09"],[1500,"0.09"]]},{"metric":{"job":"gateway"},"values":[[400,"0.03"],[500,"0.03"],[1400,"0.03"],[1500,"0.03"]]}]}}`
	expression := `sum by(job)(rate(shop_http_requests_total{code="500"}[5m])) / sum by(job)(rate(shop_http_requests_total[5m]))`
	obs := observation{Path: "/prometheus/api/v1/query_range", Expr: expression, Range: 7200, Body: []byte(body), At: time.Now()}
	g.run.Pending["query:"+expression] = obs
	if g.run.Evidence["compare"] {
		t.Fatal("a page fetch alone passed")
	}
	g.run.Actions["query:"+expression] = time.Now()
	g.applyObservationLocked(obs)
	if !g.run.Evidence["scope"] || !g.run.Evidence["rate"] || !g.run.Evidence["compare"] {
		t.Fatalf("executed result not accepted: %+v", g.run.Evidence)
	}
}
func TestPrivateTruthNotSerialized(t *testing.T) {
	g := newGateway()
	g.run = &runState{Lesson: "service", Mode: "guided", Key: "clear river kite", Evidence: map[string]bool{}, Help: map[string]int{}, Truth: &privateTruth{Affected: "payments", Onset: 1234}}
	body, err := json.Marshal(g.publicStateLocked())
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(body), "payments") || strings.Contains(string(body), "1234") {
		t.Fatalf("truth leaked before finding: %s", body)
	}
}

package world

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"
)

var Jobs = []string{"gateway", "orders", "payments", "catalog", "auth"}
var durationBuckets = []struct {
	le       string
	fraction float64
}{{"0.05", 0.32}, {"0.1", 0.67}, {"0.25", 0.94}, {"+Inf", 1}}

type World struct {
	Key        string    `json:"-"`
	Lesson     string    `json:"-"`
	Start      time.Time `json:"-"`
	Onset      time.Time `json:"-"`
	Affected   string    `json:"-"`
	Sessions   int       `json:"-"`
	CardMetric string    `json:"-"`
	CardLabel  string    `json:"-"`
}
type Truth struct {
	Affected string `json:"affected"`
	Onset    int64  `json:"onset"`
	Metric   string `json:"metric"`
	Label    string `json:"label"`
}

func New(key, lesson string, start time.Time) World {
	h := sha256.Sum256([]byte(strings.TrimSpace(strings.ToLower(key))))
	choices := []string{"orders", "payments", "catalog", "auth"}
	families := []struct{ metric, label string }{
		{"shop_cart_session_active", "session_id"},
		{"shop_checkout_attempt_active", "cart_id"},
		{"shop_search_trace_active", "search_id"},
	}
	family := families[int(h[3])%len(families)]
	start = start.UTC().Truncate(30 * time.Second)
	return World{Key: key, Lesson: lesson, Start: start, Onset: start.Add(-time.Duration(42+int(h[1]%19)) * time.Minute), Affected: choices[int(h[0])%len(choices)], Sessions: 144 + int(h[2]%49), CardMetric: family.metric, CardLabel: family.label}
}
func (w World) Truth() Truth {
	return Truth{w.Affected, w.Onset.Unix(), w.CardMetric, w.CardLabel}
}
func (w World) Origin() time.Time { return w.Start.Add(-4 * time.Hour) }
func (w World) serviceRate(job string) float64 {
	switch job {
	case "gateway":
		return 250
	case "orders":
		return 53
	case "payments":
		return 42
	case "catalog":
		return 60
	default:
		return 37
	}
}
func (w World) increment(job string, instance int, code string, step int) float64 {
	base := w.serviceRate(job) / 2
	index := 0
	for i, v := range Jobs {
		if v == job {
			index = i
			break
		}
	}
	shape := 1 + 0.06*math.Sin(float64(step)/13+float64(index)) + 0.025*math.Sin(float64(step)/41+float64(instance))
	fraction := 0.006
	if job == "gateway" {
		fraction = 0.03
	}
	if job == w.Affected && !w.Origin().Add(time.Duration(step)*30*time.Second).Before(w.Onset) {
		fraction = 0.088
	}
	if code == "200" {
		fraction = 1 - fraction
	}
	return base * shape * fraction * 30
}
func (w World) Counter(job string, instance int, code string, at time.Time) float64 {
	steps := int(at.Sub(w.Origin()) / (30 * time.Second))
	if steps < 0 {
		return 0
	}
	if steps > 100000 {
		steps = 100000
	}
	var total float64
	for i := 0; i <= steps; i++ {
		total += w.increment(job, instance, code, i)
	}
	return total
}

type Series struct {
	Metric     map[string]string `json:"metric"`
	Values     []float64         `json:"values"`
	Timestamps []int64           `json:"timestamps"`
}

func (w World) AllSeries() []map[string]string {
	out := make([]map[string]string, 0, 80+w.Sessions)
	for _, job := range Jobs {
		for instance := 1; instance <= 2; instance++ {
			labels := map[string]string{"job": job, "instance": fmt.Sprintf("%s-%d", job, instance)}
			for _, code := range []string{"200", "500"} {
				out = append(out, map[string]string{"__name__": "shop_http_requests_total", "job": job, "instance": fmt.Sprintf("%s-%d", job, instance), "code": code})
			}
			for _, bucket := range durationBuckets {
				out = append(out, map[string]string{"__name__": "shop_http_request_duration_seconds_bucket", "job": labels["job"], "instance": labels["instance"], "le": bucket.le})
			}
			for _, suffix := range []string{"_sum", "_count"} {
				out = append(out, map[string]string{"__name__": "shop_http_request_duration_seconds" + suffix, "job": labels["job"], "instance": labels["instance"]})
			}
		}
	}
	for i := 0; i < w.Sessions; i++ {
		out = append(out, map[string]string{"__name__": w.CardMetric, "job": "catalog", "instance": "catalog-1", w.CardLabel: fmt.Sprintf("id-%03d", i)})
	}
	return out
}
func (w World) Value(metric map[string]string, at time.Time) float64 {
	if metric["__name__"] == w.CardMetric {
		return 1
	}
	instance := 1
	if strings.HasSuffix(metric["instance"], "-2") {
		instance = 2
	}
	if strings.HasPrefix(metric["__name__"], "shop_http_request_duration_seconds_") {
		count := w.Counter(metric["job"], instance, "200", at) + w.Counter(metric["job"], instance, "500", at)
		switch metric["__name__"] {
		case "shop_http_request_duration_seconds_count":
			return count
		case "shop_http_request_duration_seconds_sum":
			return count * 0.12
		case "shop_http_request_duration_seconds_bucket":
			for _, bucket := range durationBuckets {
				if metric["le"] == bucket.le {
					return count * bucket.fraction
				}
			}
		}
	}
	return w.Counter(metric["job"], instance, metric["code"], at)
}
func (w World) HistoricalJSONL() []byte {
	var b strings.Builder
	end := w.Start.Add(-30 * time.Second)
	for _, metric := range w.AllSeries() {
		s := Series{Metric: metric}
		for at := w.Start.Add(-3 * time.Hour); !at.After(end); at = at.Add(30 * time.Second) {
			s.Timestamps = append(s.Timestamps, at.UnixMilli())
			s.Values = append(s.Values, w.Value(metric, at))
		}
		row, _ := json.Marshal(s)
		b.Write(row)
		b.WriteByte('\n')
	}
	return []byte(b.String())
}
func (w World) Prometheus(at time.Time) string {
	var b strings.Builder
	b.WriteString("# TYPE shop_http_requests_total counter\n")
	b.WriteString("# TYPE shop_http_request_duration_seconds histogram\n")
	fmt.Fprintf(&b, "# TYPE %s gauge\n", w.CardMetric)
	for _, m := range w.AllSeries() {
		switch m["__name__"] {
		case "shop_http_requests_total":
			fmt.Fprintf(&b, "shop_http_requests_total{job=%q,instance=%q,code=%q} %.6f\n", m["job"], m["instance"], m["code"], w.Value(m, at))
		case "shop_http_request_duration_seconds_bucket":
			fmt.Fprintf(&b, "shop_http_request_duration_seconds_bucket{job=%q,instance=%q,le=%q} %.6f\n", m["job"], m["instance"], m["le"], w.Value(m, at))
		case "shop_http_request_duration_seconds_sum", "shop_http_request_duration_seconds_count":
			fmt.Fprintf(&b, "%s{job=%q,instance=%q} %.6f\n", m["__name__"], m["job"], m["instance"], w.Value(m, at))
		default:
			fmt.Fprintf(&b, "%s{job=%q,instance=%q,%s=%q} %.0f\n", w.CardMetric, m["job"], m["instance"], w.CardLabel, m[w.CardLabel], w.Value(m, at))
		}
	}
	return b.String()
}

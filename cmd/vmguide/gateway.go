package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httputil"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

type lesson struct {
	ID, Title, Goal, Duration, Brief string
	Steps                            []step
}
type step struct {
	ID, Title string
	Hints     []string
}

var lessons = []lesson{
	{"orientation", "Find your way around", "Find a metric, use a useful time window, and read its labels.", "5–7 min", "Your teammate has asked you to find a shop metric in VictoriaMetrics. Start with the Query page and see what the labels tell you.", []step{
		{"query", "Run a shop metric over at least one hour", []string{"Find one shop metric and run it over a useful window.", "Use Query or Metrics explorer.", "A counter grows; the graph shows how it changes over time.", "Try shop_http_requests_total over the last ___ hours.", "Show me"}},
		{"answer", "Explain the labels", []string{"Use the result to say what two labels identify.", "Look under each series name in the legend or Table.", "Labels describe which service and which replica produced a series.", "Name the service label and the instance label.", "Show me"}},
	}},
	{"service", "Which service started failing?", "Find the service whose error ratio rose from its own baseline, despite a busier steady service.", "10–12 min", "A shop-wide alert says more requests are failing. Find which service changed and roughly when. The busiest service may be a distraction.", []step{
		{"scope", "Include the baseline and the change", []string{"Compare what happened before and after the alert.", "Set a range of about two hours on Query.", "The line before the rise is the baseline.", "Use the last ___ hours.", "Show me"}},
		{"rate", "Turn the request counter into a rate", []string{"A total count hides when failures happened.", "Use rate() on the request counter.", "A five-minute rate turns a counter into requests per second.", "Try rate(shop_http_requests_total{code=~\"5..\"}[___]).", "Show me"}},
		{"compare", "Compare each service's error ratio", []string{"The largest error count may be steady.", "Group by job, then divide error rate by total rate.", "Compare each line with its own earlier level.", "Try sum by(job)(rate(shop_http_requests_total{code=~\"5..\"}[5m])) / sum by(job)(rate(shop_http_requests_total[5m])).", "Show me"}},
		{"answer", "State the finding", []string{"Name the service that changed and the approximate start time.", "Use the graph and its time axis.", "Your answer should cite the ratio query you ran.", "Select a service and enter the time you saw.", "Show me"}},
	}},
	{"cardinality", "What is driving the series count?", "Use the cardinality explorer and a Query check to find a metric and ID-like label.", "8–10 min", "The shop's series count looks unusually high. Find the metric family and label responsible. A large sample rate is a different question.", []step{
		{"rank", "Inspect cardinality rankings", []string{"Look for many distinct time series.", "Open Explore cardinality in vmui.", "The metric and label rankings come from stored series, not sample rate.", "Look for a shop metric and an ID-like label.", "Show me"}},
		{"check", "Check the metric in Query", []string{"Confirm the ranked metric exists as queryable data.", "Go to Query and run the metric name.", "Each distinct label combination is one series.", "Try the ranked metric name as a query.", "Show me"}},
		{"answer", "Name the metric and label", []string{"Use both views for your conclusion.", "Look at the top metric and label rankings.", "The ID-like label makes many unique series.", "Enter the metric name and the label name.", "Show me"}},
	}},
}

func lessonByID(id string) (lesson, bool) {
	for _, v := range lessons {
		if v.ID == id {
			return v, true
		}
	}
	return lesson{}, false
}

type runState struct {
	Lesson    string
	Mode      string
	Key       string
	Started   int64
	Complete  bool
	Exploring bool
	Deadline  int64
	Evidence  map[string]bool
	Help      map[string]int
	Citation  string
	Feedback  string
	Truth     *privateTruth          `json:"-"`
	Seen      map[string]time.Time   `json:"-"`
	Actions   map[string]time.Time   `json:"-"`
	Pending   map[string]observation `json:"-"`
}
type observation struct {
	Path, Expr string
	Range      float64
	Body       []byte
	At         time.Time
}
type privateTruth struct {
	Affected string `json:"affected"`
	Onset    int64  `json:"onset"`
	Metric   string `json:"metric"`
	Label    string `json:"label"`
}
type gateway struct {
	mu     sync.Mutex
	run    *runState
	client *http.Client
	proxy  *httputil.ReverseProxy
}

func newGateway() *gateway {
	target, _ := url.Parse("http://run-vm:8428")
	g := &gateway{client: &http.Client{Timeout: 160 * time.Second}}
	p := httputil.NewSingleHostReverseProxy(target)
	old := p.Director
	p.Director = func(r *http.Request) { old(r); r.Header.Set("Accept-Encoding", "identity"); r.Host = target.Host }
	p.ModifyResponse = g.modifyResponse
	p.ErrorHandler = func(w http.ResponseWriter, r *http.Request, e error) {
		http.Error(w, "Run is preparing or has closed.", 503)
	}
	g.proxy = p
	return g
}
func urlQuery(q string) string { return url.QueryEscape(q) }
func (g *gateway) serve() error {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) { jsonReply(w, 200, map[string]bool{"ok": true}) })
	mux.HandleFunc("GET /favicon.ico", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) })
	mux.HandleFunc("GET /lab/api/catalog", g.catalog)
	mux.HandleFunc("GET /lab/api/state", g.state)
	mux.HandleFunc("POST /lab/api/start", g.start)
	mux.HandleFunc("POST /lab/api/stop", g.stop)
	mux.HandleFunc("POST /lab/api/hint", g.hint)
	mux.HandleFunc("POST /lab/api/action", g.action)
	mux.HandleFunc("POST /lab/api/answer", g.answer)
	mux.HandleFunc("POST /lab/api/demo-complete", g.demoComplete)
	mux.HandleFunc("POST /lab/api/explore", g.explore)
	mux.HandleFunc("POST /lab/api/review", g.review)
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFile(w, r, env("WEB_DIR", "web/dist")+"/index.html")
	})
	mux.Handle("/lab/", http.StripPrefix("/lab/", http.FileServer(http.Dir(env("WEB_DIR", "web/dist")))))
	mux.HandleFunc("/", g.proxyRequest)
	srv := &http.Server{Addr: ":8080", Handler: mux, ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 90 * time.Second}
	return srv.ListenAndServe()
}
func (g *gateway) catalog(w http.ResponseWriter, r *http.Request) {
	type publicLesson struct{ ID, Title, Goal, Duration string }
	out := make([]publicLesson, 0, len(lessons))
	for _, v := range lessons {
		out = append(out, publicLesson{v.ID, v.Title, v.Goal, v.Duration})
	}
	jsonReply(w, 200, out)
}
func (g *gateway) publicStateLocked() any {
	if g.run == nil {
		return map[string]any{"active": false}
	}
	v := *g.run
	v.Truth = nil
	v.Seen = nil
	l, _ := lessonByID(v.Lesson)
	next := ""
	for _, s := range l.Steps {
		if !v.Evidence[s.ID] {
			next = s.ID
			break
		}
	}
	public := map[string]any{"active": true, "run": v, "title": l.Title, "brief": l.Brief, "steps": l.Steps, "next": next}
	if v.Lesson == "cardinality" && v.Evidence["rank"] {
		public["discoveredMetric"] = g.run.Truth.Metric
	}
	return public
}
func (g *gateway) state(w http.ResponseWriter, r *http.Request) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.run != nil && g.run.Deadline > 0 && time.Now().Unix() >= g.run.Deadline && !g.run.Exploring {
		g.run.Exploring = true
	}
	jsonReply(w, 200, g.publicStateLocked())
}
func (g *gateway) controllerCall(ctx context.Context, path string, input any, output any) error {
	b, _ := json.Marshal(input)
	req, err := http.NewRequestWithContext(ctx, "POST", env("CONTROLLER_URL", "http://vmguide-controller:8090")+path, bytes.NewReader(b))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := g.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("%s: %s", resp.Status, body)
	}
	return json.NewDecoder(resp.Body).Decode(output)
}
func (g *gateway) start(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Lesson string `json:"lesson"`
		Mode   string `json:"mode"`
		Key    string `json:"key"`
	}
	if err := decodeJSON(r, &in); err != nil || !validLesson(in.Lesson) || (in.Mode != "demonstration" && in.Mode != "guided") || !regexp.MustCompile(`^[A-Za-z0-9 -]{3,80}$`).MatchString(in.Key) {
		jsonReply(w, 400, map[string]string{"error": "invalid lesson, mode, or key"})
		return
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	var out struct {
		Truth privateTruth `json:"truth"`
		Start int64        `json:"start"`
	}
	if err := g.controllerCall(r.Context(), "/start", in, &out); err != nil {
		log.Printf("start: %v", err)
		g.run = nil
		jsonReply(w, 503, map[string]string{"error": "Could not prepare data. Please try again."})
		return
	}
	g.run = &runState{Lesson: in.Lesson, Mode: in.Mode, Key: in.Key, Started: out.Start, Evidence: map[string]bool{}, Help: map[string]int{}, Truth: &out.Truth, Seen: map[string]time.Time{}, Actions: map[string]time.Time{}, Pending: map[string]observation{}}
	jsonReply(w, 200, g.publicStateLocked())
}
func (g *gateway) stop(w http.ResponseWriter, r *http.Request) {
	g.mu.Lock()
	defer g.mu.Unlock()
	var out any
	if err := g.controllerCall(r.Context(), "/stop", map[string]bool{}, &out); err != nil {
		log.Printf("stop: %v", err)
	}
	g.run = nil
	jsonReply(w, 200, map[string]bool{"ok": true})
}
func (g *gateway) hint(w http.ResponseWriter, r *http.Request) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.run == nil || g.run.Complete {
		jsonReply(w, 409, map[string]string{"error": "no active lesson"})
		return
	}
	l, _ := lessonByID(g.run.Lesson)
	for _, s := range l.Steps {
		if !g.run.Evidence[s.ID] {
			n := g.run.Help[s.ID]
			if n >= len(s.Hints) {
				n = len(s.Hints) - 1
			}
			g.run.Help[s.ID] = n + 1
			message := s.Hints[n]
			if n == 4 && s.ID == "answer" {
				switch g.run.Lesson {
				case "orientation":
					message = "The labels are job for the service and instance for the replica. The counter value is the cumulative request count."
				case "service":
					message = fmt.Sprintf("The ratio rose for %s around %s. Use the graph to check why gateway is a decoy.", g.run.Truth.Affected, time.Unix(g.run.Truth.Onset, 0).Local().Format("15:04"))
				case "cardinality":
					message = "The top family is " + g.run.Truth.Metric + "; the ID-like label is " + g.run.Truth.Label + "."
				}
			}
			jsonReply(w, 200, map[string]any{"hint": message, "rung": n + 1})
			return
		}
	}
	jsonReply(w, 409, map[string]string{"error": "no remaining step"})
}
func (g *gateway) action(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Kind string `json:"kind"`
		Expr string `json:"expr"`
	}
	if err := decodeJSON(r, &in); err != nil {
		jsonReply(w, 400, map[string]string{"error": "invalid action"})
		return
	}
	key := ""
	if in.Kind == "query" && len(in.Expr) > 0 && len(in.Expr) < 8192 {
		key = "query:" + in.Expr
	}
	if in.Kind == "cardinality" {
		key = "cardinality"
	}
	if key == "" {
		jsonReply(w, 400, map[string]string{"error": "invalid action"})
		return
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.run == nil || g.run.Complete {
		jsonReply(w, 409, map[string]string{"error": "no active lesson"})
		return
	}
	g.run.Actions[key] = time.Now()
	if pending, ok := g.run.Pending[key]; ok && time.Since(pending.At) < 30*time.Second {
		g.applyObservationLocked(pending)
		delete(g.run.Pending, key)
		delete(g.run.Actions, key)
	}
	jsonReply(w, 200, map[string]bool{"ok": true})
}
func (g *gateway) answer(w http.ResponseWriter, r *http.Request) {
	var in struct {
		First  string `json:"first"`
		Second string `json:"second"`
		Third  string `json:"third"`
	}
	if err := decodeJSON(r, &in); err != nil {
		jsonReply(w, 400, map[string]string{"error": "invalid answer"})
		return
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	run := g.run
	if run == nil || run.Mode != "guided" || run.Complete {
		jsonReply(w, 409, map[string]string{"error": "no guided lesson"})
		return
	}
	good := false
	switch run.Lesson {
	case "orientation":
		good = run.Evidence["query"] && strings.EqualFold(strings.TrimSpace(in.First), "job") && strings.EqualFold(strings.TrimSpace(in.Second), "instance") && (strings.Contains(strings.ToLower(in.Third), "request") || strings.Contains(strings.ToLower(in.Third), "count"))
	case "service":
		when, err := time.Parse(time.RFC3339, strings.TrimSpace(in.Second))
		good = run.Evidence["compare"] && strings.EqualFold(strings.TrimSpace(in.First), run.Truth.Affected) && err == nil && abs64(when.Unix()-run.Truth.Onset) <= 15*60
	case "cardinality":
		good = run.Evidence["rank"] && run.Evidence["check"] && strings.EqualFold(strings.TrimSpace(in.First), run.Truth.Metric) && strings.EqualFold(strings.TrimSpace(in.Second), run.Truth.Label) && in.Third == "series"
	}
	if !good {
		jsonReply(w, 200, map[string]any{"correct": false, "message": "Look at the evidence again. Your answer should match the executed result."})
		return
	}
	run.Evidence["answer"] = true
	g.finishLocked()
	jsonReply(w, 200, map[string]any{"correct": true, "state": g.publicStateLocked()})
}
func abs64(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
}
func (g *gateway) finishLocked() {
	g.run.Complete = true
	g.run.Deadline = time.Now().Add(10 * time.Minute).Unix()
	t := g.run.Truth
	switch g.run.Lesson {
	case "orientation":
		g.run.Feedback = "The job label names the service and instance names a replica. The counter value is the cumulative request count; rate() turns its change into requests per second."
	case "service":
		g.run.Feedback = fmt.Sprintf("%s changed around %s. Its error ratio rose from its own baseline; gateway had more absolute errors but stayed steady. Evidence: %s", t.Affected, time.Unix(t.Onset, 0).Local().Format("15:04"), g.run.Citation)
	case "cardinality":
		g.run.Feedback = fmt.Sprintf("%s has many distinct series because %s takes many values. The cardinality explorer counts series; it is not a sample-rate chart.", t.Metric, t.Label)
	}
	deadline := g.run.Deadline
	finishedRun := g.run
	go func() {
		time.Sleep(time.Until(time.Unix(deadline, 0)))
		g.mu.Lock()
		defer g.mu.Unlock()
		if g.run == finishedRun {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			var out any
			_ = g.controllerCall(ctx, "/stop", map[string]bool{}, &out)
		}
	}()
}
func (g *gateway) demoComplete(w http.ResponseWriter, r *http.Request) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.run == nil || g.run.Mode != "demonstration" {
		jsonReply(w, 409, map[string]string{"error": "no demonstration"})
		return
	}
	l, _ := lessonByID(g.run.Lesson)
	for _, s := range l.Steps {
		if s.ID != "answer" && !g.run.Evidence[s.ID] {
			jsonReply(w, 409, map[string]string{"error": "Demonstration must use vmui and produce evidence first."})
			return
		}
	}
	g.run.Evidence["answer"] = true
	g.finishLocked()
	jsonReply(w, 200, g.publicStateLocked())
}
func (g *gateway) explore(w http.ResponseWriter, r *http.Request) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.run == nil || !g.run.Complete {
		jsonReply(w, 409, map[string]string{"error": "lesson not complete"})
		return
	}
	g.run.Exploring = true
	jsonReply(w, 200, g.publicStateLocked())
}
func (g *gateway) review(w http.ResponseWriter, r *http.Request) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.run == nil || !g.run.Complete {
		jsonReply(w, 409, map[string]string{"error": "lesson not complete"})
		return
	}
	g.run.Exploring = false
	jsonReply(w, 200, g.publicStateLocked())
}
func (g *gateway) proxyRequest(w http.ResponseWriter, r *http.Request) {
	g.mu.Lock()
	active := g.run != nil && (g.run.Deadline == 0 || time.Now().Unix() < g.run.Deadline)
	g.mu.Unlock()
	if !active {
		http.Error(w, "Choose a lesson first.", 503)
		return
	}
	if !allowedVMRequest(r) {
		http.Error(w, "This lab allows read-only exploration in vmui.", 403)
		return
	}
	if r.Method == "POST" {
		body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
		if err != nil {
			http.Error(w, "Invalid request", 400)
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(body))
		_ = r.ParseForm()
		r.Body = io.NopCloser(bytes.NewReader(body))
		r.ContentLength = int64(len(body))
	}
	g.proxy.ServeHTTP(w, r)
}
func allowedVMRequest(r *http.Request) bool {
	path := r.URL.Path
	if strings.Contains(path, "..") || strings.Contains(path, "%2f") {
		return false
	}
	if strings.HasPrefix(path, "/api/") || strings.HasPrefix(path, "/prometheus/api/") {
		p := strings.TrimPrefix(path, "/prometheus")
		allowed := []string{"/api/v1/query", "/api/v1/query_range", "/api/v1/series", "/api/v1/labels", "/api/v1/label/", "/api/v1/metadata", "/api/v1/status/tsdb", "/api/v1/status/metric_names_stats", "/api/v1/status/top_queries", "/api/v1/status/active_queries", "/api/v1/status/flags"}
		ok := false
		for _, a := range allowed {
			if p == a || strings.HasPrefix(p, a+"/") {
				ok = true
				break
			}
		}
		if !ok {
			return false
		}
		return r.Method == "GET" || r.Method == "HEAD" || (r.Method == "POST" && (p == "/api/v1/query" || p == "/api/v1/query_range" || p == "/api/v1/series"))
	}
	if r.Method != "GET" && r.Method != "HEAD" {
		return false
	}
	return strings.HasPrefix(path, "/vmui") || strings.HasPrefix(path, "/prometheus/vmui/") || strings.HasPrefix(path, "/static/") || path == "/favicon.ico"
}
func (g *gateway) modifyResponse(resp *http.Response) error {
	path := resp.Request.URL.Path
	if strings.HasPrefix(path, "/vmui") && strings.Contains(resp.Header.Get("Content-Type"), "text/html") {
		body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		resp.Body.Close()
		if err != nil {
			return err
		}
		html := strings.Replace(string(body), "</head>", `<script defer src="/lab/coach.js"></script></head>`, 1)
		resp.Body = io.NopCloser(strings.NewReader(html))
		resp.ContentLength = int64(len(html))
		resp.Header.Set("Content-Length", strconv.Itoa(len(html)))
		resp.Header.Del("ETag")
		return nil
	}
	if resp.StatusCode != 200 || !(strings.HasSuffix(path, "/api/v1/query") || strings.HasSuffix(path, "/api/v1/query_range") || strings.HasSuffix(path, "/api/v1/status/tsdb")) {
		return nil
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	resp.Body.Close()
	if err != nil {
		return err
	}
	resp.Body = io.NopCloser(bytes.NewReader(body))
	resp.ContentLength = int64(len(body))
	resp.Header.Set("Content-Length", strconv.Itoa(len(body)))
	g.observe(resp.Request, path, body)
	return nil
}
func (g *gateway) observe(req *http.Request, path string, body []byte) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.run == nil || g.run.Complete {
		return
	}
	obs := observation{Path: path, Body: body, At: time.Now()}
	if strings.HasSuffix(path, "/api/v1/status/tsdb") {
		if !bytes.Contains(body, []byte(g.run.Truth.Metric)) || !bytes.Contains(body, []byte(g.run.Truth.Label)) {
			return
		}
		if actionAt, ok := g.run.Actions["cardinality"]; ok && time.Since(actionAt) < 30*time.Second {
			g.applyObservationLocked(obs)
			delete(g.run.Actions, "cardinality")
		} else {
			g.run.Pending["cardinality"] = obs
		}
		return
	}
	_ = req.ParseForm()
	expr := req.Form.Get("query")
	if expr == "" {
		return
	}
	obs.Expr = expr
	obs.Range = rangeSeconds(req)
	key := "query:" + expr
	if actionAt, ok := g.run.Actions[key]; ok && time.Since(actionAt) < 30*time.Second {
		g.applyObservationLocked(obs)
		delete(g.run.Actions, key)
	} else {
		g.run.Pending[key] = obs
	}
}
func (g *gateway) applyObservationLocked(obs observation) {
	if g.run == nil || g.run.Complete {
		return
	}
	path, expr, body := obs.Path, obs.Expr, obs.Body
	if strings.HasSuffix(path, "/api/v1/status/tsdb") {
		if g.run.Lesson == "cardinality" && bytes.Contains(body, []byte(g.run.Truth.Metric)) && bytes.Contains(body, []byte(g.run.Truth.Label)) {
			g.run.Evidence["rank"] = true
		}
		return
	}
	sig := fmt.Sprintf("%s|%.0f", expr, obs.Range)
	if last, ok := g.run.Seen[sig]; ok && time.Since(last) < 10*time.Second {
		return
	}
	g.run.Seen[sig] = time.Now()
	result := parseResult(body)
	if !result.Valid || len(result.Series) == 0 {
		return
	}
	lesson := g.run.Lesson
	lower := strings.ToLower(expr)
	if lesson == "orientation" && strings.Contains(lower, "shop_") && obs.Range >= 3600 {
		g.run.Evidence["query"] = true
		g.run.Citation = expr
	}
	if lesson == "service" {
		if obs.Range >= 5400 && result.HasBaseline(g.run.Truth.Onset) {
			g.run.Evidence["scope"] = true
		}
		if strings.Contains(lower, "shop_http_requests_total") && regexp.MustCompile(`(?i)(rate|irate|increase)\s*\(`).MatchString(expr) {
			g.run.Evidence["rate"] = true
		}
		if g.run.Evidence["scope"] && g.run.Evidence["rate"] && strings.Contains(lower, "code") && strings.Contains(lower, "/") && result.ShowsRatioChange(g.run.Truth.Affected, g.run.Truth.Onset) {
			g.run.Evidence["compare"] = true
			g.run.Citation = expr
		}
	}
	if lesson == "cardinality" && strings.Contains(lower, strings.ToLower(g.run.Truth.Metric)) && g.run.Evidence["rank"] {
		g.run.Evidence["check"] = true
		g.run.Citation = expr
	}
}
func rangeSeconds(req *http.Request) float64 {
	_ = req.ParseForm()
	start, e1 := strconv.ParseFloat(req.Form.Get("start"), 64)
	end, e2 := strconv.ParseFloat(req.Form.Get("end"), 64)
	if e1 != nil || e2 != nil {
		return 0
	}
	return end - start
}

package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os/exec"
	"regexp"
	"strings"
	"sync"
	"time"

	"victoria-guide/internal/world"
)

const runNetwork = "vmguide-run"

type controller struct {
	mu     sync.Mutex
	active bool
	client *http.Client
}
type startRequest struct {
	Lesson string `json:"lesson"`
	Key    string `json:"key"`
}
type startReply struct {
	Truth world.Truth `json:"truth"`
	Start int64       `json:"start"`
}

func newController() *controller { return &controller{client: &http.Client{Timeout: 15 * time.Second}} }
func (c *controller) serve() error {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) { jsonReply(w, 200, map[string]bool{"ok": true}) })
	mux.HandleFunc("POST /start", func(w http.ResponseWriter, r *http.Request) {
		var req startRequest
		if err := decodeJSON(r, &req); err != nil || !validLesson(req.Lesson) || !regexp.MustCompile(`^[a-zA-Z0-9 -]{3,80}$`).MatchString(req.Key) {
			jsonReply(w, 400, map[string]string{"error": "invalid lesson or key"})
			return
		}
		c.mu.Lock()
		defer c.mu.Unlock()
		ctx, cancel := context.WithTimeout(r.Context(), 150*time.Second)
		defer cancel()
		reply, err := c.start(ctx, req)
		if err != nil {
			log.Printf("run start: %v", err)
			_ = c.cleanup(context.Background())
			jsonReply(w, 503, map[string]string{"error": "run preparation failed; check controller logs"})
			return
		}
		jsonReply(w, 200, reply)
	})
	mux.HandleFunc("POST /stop", func(w http.ResponseWriter, r *http.Request) {
		c.mu.Lock()
		defer c.mu.Unlock()
		if err := c.cleanup(r.Context()); err != nil {
			jsonReply(w, 500, map[string]string{"error": err.Error()})
			return
		}
		jsonReply(w, 200, map[string]bool{"ok": true})
	})
	return http.ListenAndServe(":8090", mux)
}
func validLesson(id string) bool {
	return id == "orientation" || id == "service" || id == "cardinality"
}
func docker(ctx context.Context, args ...string) error {
	cmd := exec.CommandContext(ctx, "docker", args...)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("docker %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(string(output)))
	}
	return nil
}
func dockerIgnore(ctx context.Context, args ...string) {
	if err := docker(ctx, args...); err != nil {
		log.Printf("cleanup: %v", err)
	}
}
func (c *controller) cleanup(ctx context.Context) error {
	for _, name := range []string{"vmguide-run-agent", "vmguide-run-exporter", "vmguide-run-vm"} {
		dockerIgnore(ctx, "rm", "-f", name)
	}
	for _, name := range []string{"vmguide-gateway", "vmguide-controller"} {
		dockerIgnore(ctx, "network", "disconnect", "-f", runNetwork, name)
	}
	dockerIgnore(ctx, "network", "rm", runNetwork)
	c.active = false
	return nil
}
func (c *controller) start(ctx context.Context, req startRequest) (startReply, error) {
	_ = c.cleanup(ctx)
	start := time.Now().UTC().Truncate(30 * time.Second)
	worldRun := world.New(req.Key, req.Lesson, start)
	if err := docker(ctx, "network", "create", "--label", "vmguide.run=true", runNetwork); err != nil {
		return startReply{}, err
	}
	for _, name := range []string{"vmguide-gateway", "vmguide-controller"} {
		if err := docker(ctx, "network", "connect", runNetwork, name); err != nil {
			return startReply{}, err
		}
	}
	if err := docker(ctx, "run", "-d", "--name", "vmguide-run-vm", "--network", runNetwork, "--network-alias", "run-vm", "--label", "vmguide.run=true", "--memory", "1250m",
		env("VM_IMAGE", "victoriametrics/victoria-metrics:v1.157.0"), "-storageDataPath=/vm-data", "-retentionPeriod=1d"); err != nil {
		return startReply{}, err
	}
	if err := docker(ctx, "run", "-d", "--name", "vmguide-run-exporter", "--network", runNetwork, "--network-alias", "run-exporter", "--label", "vmguide.run=true",
		"-e", "LAB_KEY="+req.Key, "-e", "LAB_LESSON="+req.Lesson, "-e", fmt.Sprintf("LAB_START_UNIX=%d", start.Unix()),
		env("APP_IMAGE", "victoria-guide:local"), "exporter"); err != nil {
		return startReply{}, err
	}
	if err := c.waitVM(ctx); err != nil {
		return startReply{}, err
	}
	data := worldRun.HistoricalJSONL()
	importReq, err := http.NewRequestWithContext(ctx, "POST", "http://run-vm:8428/api/v1/import", bytes.NewReader(data))
	if err != nil {
		return startReply{}, err
	}
	importReq.Header.Set("Content-Type", "application/json")
	resp, err := c.client.Do(importReq)
	if err != nil {
		return startReply{}, err
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
	resp.Body.Close()
	if resp.StatusCode >= 300 {
		return startReply{}, fmt.Errorf("history import: %s %s", resp.Status, body)
	}
	_, _ = c.client.Get("http://run-vm:8428/internal/resetRollupResultCache")
	if err := docker(ctx, "run", "-d", "--name", "vmguide-run-agent", "--network", runNetwork, "--label", "vmguide.run=true", "--memory", "300m",
		"-v", env("LAB_ROOT", "/opt/victoria-guide")+"/ops/vmagent.yml:/etc/vmagent/scrape.yml:ro",
		env("AGENT_IMAGE", "victoriametrics/vmagent:v1.157.0"), "-promscrape.config=/etc/vmagent/scrape.yml", "-remoteWrite.url=http://run-vm:8428/api/v1/write"); err != nil {
		return startReply{}, err
	}
	if err := c.waitEvidence(ctx, worldRun); err != nil {
		return startReply{}, err
	}
	c.active = true
	return startReply{Truth: worldRun.Truth(), Start: start.Unix()}, nil
}
func (c *controller) waitVM(ctx context.Context) error {
	for {
		req, _ := http.NewRequestWithContext(ctx, "GET", "http://run-vm:8428/api/v1/query?query=1", nil)
		resp, err := c.client.Do(req)
		if err == nil {
			io.Copy(io.Discard, resp.Body)
			resp.Body.Close()
			if resp.StatusCode == 200 {
				return nil
			}
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(300 * time.Millisecond):
		}
	}
}
func (c *controller) waitEvidence(ctx context.Context, w world.World) error {
	ratio := `sum by (job) (rate(shop_http_requests_total{code="500"}[5m])) / sum by (job) (rate(shop_http_requests_total[5m]))`
	for {
		ready := true
		endpoints := []string{
			"http://run-vm:8428/api/v1/query?query=" + urlQuery("up{job=\"shop-fleet\"}"),
			fmt.Sprintf("http://run-vm:8428/api/v1/query_range?query=%s&start=%d&end=%d&step=60s", urlQuery(ratio), w.Start.Add(-2*time.Hour).Unix(), time.Now().Unix()),
			"http://run-vm:8428/api/v1/status/tsdb?topN=10",
		}
		for i, endpoint := range endpoints {
			req, _ := http.NewRequestWithContext(ctx, "GET", endpoint, nil)
			resp, err := c.client.Do(req)
			if err != nil {
				ready = false
				break
			}
			body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
			resp.Body.Close()
			if err != nil || resp.StatusCode != 200 {
				ready = false
				break
			}
			switch i {
			case 0:
				result := parseResult(body)
				ready = ready && result.Valid && len(result.Series) > 0 && result.Series[0].Points[0].Value == 1
			case 1:
				result := parseResult(body)
				ready = ready && result.HasBaseline(w.Onset.Unix()) && result.ShowsRatioChange(w.Affected, w.Onset.Unix()) && !result.ShowsRatioChange("gateway", w.Onset.Unix())
			case 2:
				ready = ready && bytes.Contains(body, []byte(w.CardMetric)) && bytes.Contains(body, []byte(w.CardLabel))
			}
			if !ready {
				break
			}
		}
		if ready {
			return nil
		}
		select {
		case <-ctx.Done():
			return errors.New("reference query, decoy, scrape, or cardinality evidence not ready")
		case <-time.After(500 * time.Millisecond):
		}
	}
}

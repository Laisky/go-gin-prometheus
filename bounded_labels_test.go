package ginprometheus

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/prometheus/client_golang/prometheus"
)

// Test actual requests and the registry, not just a pure string mapper.
func TestBoundedRequestLabels(t *testing.T) {
	oldRegisterer, oldGatherer := prometheus.DefaultRegisterer, prometheus.DefaultGatherer
	registry := prometheus.NewRegistry()
	prometheus.DefaultRegisterer, prometheus.DefaultGatherer = registry, registry
	t.Cleanup(func() { prometheus.DefaultRegisterer, prometheus.DefaultGatherer = oldRegisterer, oldGatherer })
	engine := gin.New()
	metrics := NewPrometheus("bounded")
	// Even if a caller previously configured raw context names, bounded mode must win.
	metrics.URLLabelFromContext = "route_override"
	metrics.UseBoundedRequestLabels("mcp.example.test")
	metrics.Use(engine)
	engine.GET("/items/:id", func(c *gin.Context) { c.Set("route_override", "synthetic-raw-value"); c.String(200, "ok") })
	engine.NoRoute(func(c *gin.Context) { c.String(404, "not found") })
	requests := []struct{ method, path, host string }{
		{"GET", "/items/synthetic-user-alice", "mcp.example.test:443"},
		{"GET", "/items/synthetic-user-bob", "MCP.EXAMPLE.TEST"},
		{"GET", "/items/synthetic-user-charlie", "synthetic-evil-host.test"},
		{"SYNTHETIC-METHOD", "/synthetic-private-path", "synthetic-evil-host.test"},
		{"SYNTHETIC-METHOD-2", "/synthetic-private-path-2", "synthetic-other-host.test"},
	}
	for _, req := range requests {
		r := httptest.NewRequest(req.method, req.path, nil)
		r.Host = req.host
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, r)
		if rec.Code != 200 && rec.Code != 404 {
			t.Fatalf("unexpected status: %d", rec.Code)
		}
	}
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if rec.Code != 200 {
		t.Fatalf("metrics returned %d", rec.Code)
	}
	if strings.Contains(rec.Body.String(), "synthetic-") {
		t.Error("raw path, host, method or context value reached the metrics endpoint")
	}
	families, err := registry.Gather()
	if err != nil {
		t.Fatal(err)
	}
	var requestsSeen, histCount uint64
	var counterSeries, histSeries int
	for _, family := range families {
		if family.GetName() != "bounded_requests_total" && family.GetName() != "bounded_request_duration_seconds" {
			continue
		}
		for _, metric := range family.Metric {
			labels := map[string]string{}
			for _, l := range metric.Label {
				labels[l.GetName()] = l.GetValue()
			}
			if labels["url"] != "/items/:id" && labels["url"] != "unmatched" {
				t.Errorf("unbounded url label: %s", labels["url"])
			}
			if labels["method"] != "GET" && labels["method"] != "OTHER" {
				t.Errorf("unbounded method: %s", labels["method"])
			}
			if family.GetName() == "bounded_requests_total" {
				if labels["host"] != "mcp.example.test" && labels["host"] != "other" {
					t.Errorf("unbounded host: %s", labels["host"])
				}
				counterSeries++
				requestsSeen += uint64(metric.GetCounter().GetValue())
			} else {
				histSeries++
				histCount += metric.GetHistogram().GetSampleCount()
			}
		}
	}
	if counterSeries != 3 || histSeries != 2 || requestsSeen != 5 || histCount != 5 {
		t.Errorf("wrong bounded metrics: counters=%d histograms=%d counts=%d/%d", counterSeries, histSeries, requestsSeen, histCount)
	}
}

func TestLegacyLabelsRemainUnchanged(t *testing.T) {
	oldRegisterer, oldGatherer := prometheus.DefaultRegisterer, prometheus.DefaultGatherer
	registry := prometheus.NewRegistry()
	prometheus.DefaultRegisterer, prometheus.DefaultGatherer = registry, registry
	t.Cleanup(func() { prometheus.DefaultRegisterer, prometheus.DefaultGatherer = oldRegisterer, oldGatherer })
	engine := gin.New()
	metrics := NewPrometheus("legacy")
	metrics.Use(engine)
	engine.GET("/items/:id", func(c *gin.Context) { c.String(200, "ok") })
	req := httptest.NewRequest(http.MethodGet, "/items/legacy-id", nil)
	req.Host = "Legacy.Example.Test:8080"
	engine.ServeHTTP(httptest.NewRecorder(), req)
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	body := rec.Body.String()
	if !strings.Contains(body, `url="/items/legacy-id"`) || !strings.Contains(body, `host="Legacy.Example.Test:8080"`) {
		t.Fatal("historical labels changed for callers who did not opt in")
	}
}

func TestBoundedAllowlistNormalization(t *testing.T) {
	for host, want := range map[string]string{"MCP.EXAMPLE.TEST:443": "mcp.example.test", "Example.Test.": "example.test", "[::1]:443": "::1", "[::1]": "::1"} {
		if got := canonicalMetricHost(host); got != want {
			t.Fatalf("host %q = %q; want %q", host, got, want)
		}
	}
}

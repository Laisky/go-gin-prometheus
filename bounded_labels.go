package ginprometheus

import (
	"net"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

// boundedRequestLabels maps only trusted route templates and configured virtual
// hosts to labels. It never uses caller-controlled request paths or methods that
// are outside the standard HTTP method set.
type boundedRequestLabels struct {
	hosts map[string]struct{}
}

// UseBoundedRequestLabels opts into bounded labels for both request counters
// and duration histograms. Call before installing middleware or serving requests.
// The existing metric family names and label keys are unchanged; the url label
// is the registered Gin route template (or "unmatched"), unknown methods become
// "OTHER", and host labels are restricted to the supplied exact host allowlist
// (other hosts become "other"). Configured hosts are case-insensitive and ports
// are ignored. If no hosts are configured, all requests use "other".
// This deliberately overrides ReqCntURLLabelMappingFn and URLLabelFromContext
// in bounded mode, so raw user paths cannot re-enter metric labels through them.
// Without this opt-in, the historical behavior is unchanged.
func (p *Prometheus) UseBoundedRequestLabels(allowedHosts ...string) {
	policy := &boundedRequestLabels{hosts: make(map[string]struct{}, len(allowedHosts))}
	for _, host := range allowedHosts {
		if host = canonicalMetricHost(host); host != "" {
			policy.hosts[host] = struct{}{}
		}
	}
	p.boundedLabels = policy
}

func canonicalMetricHost(host string) string {
	host = strings.TrimSpace(host)
	if name, _, err := net.SplitHostPort(host); err == nil {
		host = name
	}
	return strings.ToLower(strings.TrimSuffix(strings.TrimSuffix(strings.TrimPrefix(host, "["), "]"), "."))
}

func (p *boundedRequestLabels) labels(c *gin.Context) (route, method, host string) {
	route = c.FullPath()
	if route == "" {
		route = "unmatched"
	}
	method = c.Request.Method
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodPost, http.MethodPut, http.MethodPatch,
		http.MethodDelete, http.MethodConnect, http.MethodOptions, http.MethodTrace:
	default:
		method = "OTHER"
	}
	host = canonicalMetricHost(c.Request.Host)
	if _, ok := p.hosts[host]; !ok {
		host = "other"
	}
	return
}

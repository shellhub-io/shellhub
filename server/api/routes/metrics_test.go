package routes

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo/v5"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMetricsLabelsTakeNoValueTheClientChooses(t *testing.T) {
	registry := prometheus.NewRegistry()

	router := echo.New()
	require.NoError(t, WithMetrics(registry)(router, nil))
	router.Any("/api/info", func(c *echo.Context) error { return c.NoContent(http.StatusOK) })

	for i := range 50 {
		for _, req := range []*http.Request{
			httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/info", nil),
			httptest.NewRequestWithContext(t.Context(), fmt.Sprintf("M%d", i), "/api/info", nil),
			httptest.NewRequestWithContext(t.Context(), http.MethodGet, fmt.Sprintf("/api/x%d", i), nil),
		} {
			req.Host = fmt.Sprintf("h%d.example", i)
			router.ServeHTTP(httptest.NewRecorder(), req)
		}
	}

	families, err := registry.Gather()
	require.NoError(t, err)

	series := map[string]map[string]bool{}

	for _, family := range families {
		if family.GetName() != "api_requests_total" {
			continue
		}

		for _, metric := range family.GetMetric() {
			for _, label := range metric.GetLabel() {
				if series[label.GetName()] == nil {
					series[label.GetName()] = map[string]bool{}
				}

				series[label.GetName()][label.GetValue()] = true
			}
		}
	}

	assert.Equal(t, map[string]bool{"": true}, series["host"])
	assert.Equal(t, map[string]bool{http.MethodGet: true, "OTHER": true}, series["method"])
	assert.Len(t, series["url"], 2)
}

package server

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestConfigDefaultsPort(t *testing.T) {
	config := Config{}.withDefaults()
	require.Equal(t, DefaultPort, config.Port)

	config = Config{Port: 9000}.withDefaults()
	require.Equal(t, 9000, config.Port)
}

func TestHealth(t *testing.T) {
	router, err := newRouter()
	require.NoError(t, err)

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api/health", http.NoBody)
	router.ServeHTTP(recorder, request)

	require.Equal(t, http.StatusOK, recorder.Code)
	require.JSONEq(t, `{"status":"ok"}`, recorder.Body.String())
}

func TestUnknownRoute(t *testing.T) {
	router, err := newRouter()
	require.NoError(t, err)

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api/unknown", http.NoBody)
	router.ServeHTTP(recorder, request)

	require.Equal(t, http.StatusNotFound, recorder.Code)
}

func TestFrontend(t *testing.T) {
	router, err := newRouter()
	require.NoError(t, err)

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/", http.NoBody)
	router.ServeHTTP(recorder, request)

	require.Equal(t, http.StatusOK, recorder.Code)
}

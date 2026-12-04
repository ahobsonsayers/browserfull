package server

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/go-chi/httplog/v2"

	oapimiddleware "github.com/oapi-codegen/nethttp-middleware"
)

func createLoggerMiddleware() func(http.Handler) http.Handler {
	logger := httplog.NewLogger(
		"browserfull",
		httplog.Options{
			LogLevel:       slog.LevelDebug,
			RequestHeaders: true,
			Concise:        true,
		},
	)

	// This middleware includes the recover middleware
	return httplog.RequestLogger(logger)
}

func createOapiValidationMiddleware() (func(http.Handler) http.Handler, error) {
	spec, err := GetSpec()
	if err != nil {
		return nil, fmt.Errorf("failed to load openapi spec: %w", err)
	}

	// Set server url to the mount path so request validation does not fail.
	// See: https://github.com/oapi-codegen/oapi-codegen/issues/1123
	spec.Servers = openapi3.Servers{{URL: "/"}}

	return oapimiddleware.OapiRequestValidatorWithOptions(
		spec,
		&oapimiddleware.Options{
			SilenceServersWarning: true,
			Options: openapi3filter.Options{
				AuthenticationFunc: func(_ context.Context, _ *openapi3filter.AuthenticationInput) error {
					return nil // Do nothing
				},
			},
		},
	), nil
}

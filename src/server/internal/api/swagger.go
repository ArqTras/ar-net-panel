package api

import (
	"net/http"
	"os"

	"github.com/go-chi/chi/v5"
	httpSwagger "github.com/swaggo/http-swagger"
)

// swaggerHandler returns a handler for serving Swagger UI.
// The generated OpenAPI spec is expected at ./docs/swagger.json relative to the server binary.
func swaggerHandler(swaggerPath string) http.Handler {
	r := chi.NewRouter()

	// Check if swagger is enabled via environment variable
	enabled := os.Getenv("ARNET_SWAGGER_ENABLED")
	if enabled != "true" && enabled != "1" {
		r.Get("/*", func(w http.ResponseWriter, r *http.Request) {
			writeErr(w, 404, "not_found", "Swagger UI is disabled. Set ARNET_SWAGGER_ENABLED=true to enable.")
		})
		return r
	}

	// Default swagger UI path
	if swaggerPath == "" {
		swaggerPath = "/swagger"
	}

	// Serve swagger UI at /swagger/index.html
	r.Handle(swaggerPath+"/", httpSwagger.WrapHandler)
	r.Get(swaggerPath, func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, swaggerPath+"/index.html", http.StatusMovedPermanently)
	})

	// Also serve the raw OpenAPI spec files
	r.Get("/docs/swagger.json", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFile(w, r, "./docs/swagger.json")
	})
	r.Get("/docs/swagger.yaml", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFile(w, r, "./docs/swagger.yaml")
	})

	return r
}
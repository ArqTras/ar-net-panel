# Ar-Net Control Panel Makefile

.PHONY: build test swagger swagger-gen clean

# Go parameters
GO := go
GOFLAGS := -mod=mod
SERVER_DIR := src/server
CMD_DIR := src/server/cmd/arnet-server

# Build the server
build:
	cd $(CMD_DIR) && $(GO) build $(GOFLAGS) -o ../../../bin/arnet-panel .

# Run tests
test:
	cd $(SERVER_DIR) && $(GO) test $(GOFLAGS) ./...

# Generate Swagger/OpenAPI documentation
swagger-gen:
	cd $(SERVER_DIR) && $(GO) run github.com/swaggo/swag/cmd/swag@v1.16.4 init -g ./docs/docs.go -o ./docs --exclude vendor

# Alias for swagger-gen
swagger: swagger-gen

# Clean generated files
clean:
	rm -f $(SERVER_DIR)/docs/swagger.json $(SERVER_DIR)/docs/swagger.yaml $(SERVER_DIR)/docs/docs.go
	rm -rf bin/

# Verify Swagger spec (requires swagger-codegen or similar)
swagger-verify:
	@echo "Verifying swagger.json..."
	@command -v swagger-codegen >/dev/null 2>&1 || { echo "swagger-codegen not installed. Install it to verify the spec."; exit 1; }
	swagger-codegen validate -i $(SERVER_DIR)/docs/swagger.json

# Run server with Swagger UI enabled
run-swagger:
	cd $(CMD_DIR) && ARNET_SWAGGER_ENABLED=true $(GO) run $(GOFLAGS) .

# Development server with hot reload (requires air)
dev:
	air -c .air.toml

# Format code
fmt:
	cd $(SERVER_DIR) && $(GO) fmt $(GOFLAGS) ./...

# Tidy dependencies
tidy:
	cd $(SERVER_DIR) && $(GO) mod tidy $(GOFLAGS)
	cd $(SERVER_DIR) && $(GO) mod vendor $(GOFLAGS)

# Full build pipeline
all: tidy swagger-gen build test
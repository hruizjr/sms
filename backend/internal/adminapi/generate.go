// Package adminapi contains only code generated from the platform administration API contract
// (contracts/openapi/admin-api-v1.yaml; Phase 4 Group 8, G8-18) by oapi-codegen, plus this directive
// and the generator configuration in oapi-codegen.yaml. Never edit adminapi.gen.go by hand: change the
// specification or the configuration, then regenerate from backend/:
//
//	go generate ./internal/adminapi/...
//
// The generated code routes requests and binds parameters only. Authentication, the Origin and CSRF
// checks, permission checks and request validation are done by the handlers in internal/httpserver,
// which only cmd/admin mounts.
package adminapi

//go:generate go tool -modfile=../../tools/go.mod oapi-codegen -config oapi-codegen.yaml ../../../contracts/openapi/admin-api-v1.yaml

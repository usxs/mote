// Package mote contains the embedded API description served by the Mote server.
package mote

import _ "embed"

// OpenAPI is the machine-readable API description served at
// /api/v1/openapi.yaml.
//
//go:embed api/openapi.yaml
var OpenAPI []byte

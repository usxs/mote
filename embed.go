// Package mote contains the embedded assets shared by the Mote server and CLI.
//
// The `frontend` directory is the canonical, zero-build frontend template. It is
// embedded so the setup wizard can package it into a deployable ZIP and so the
// server can serve a live preview without shipping the files separately.
package mote

import "embed"

// Frontend is the public frontend template (HTML/CSS/JS, no build step).
//
//go:embed all:frontend
var Frontend embed.FS

// OpenAPI is the machine-readable API description served at
// /api/v1/openapi.yaml.
//
//go:embed api/openapi.yaml
var OpenAPI []byte

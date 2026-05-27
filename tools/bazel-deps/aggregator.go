// Package bazeldeps is a synthetic aggregator module that imports every
// direct Go dependency of every service / CLI in the monorepo. Its sole
// purpose is to feed a single, fully-resolved go.mod / go.sum into Bazel's
// gazelle `go_deps.from_file` extension.
//
// Why: gazelle's bzlmod integration only allows ONE `go_deps.from_file` tag
// per Bazel module. Our daily `go build` workflow uses `go.work` to compose
// independent per-service go.mod files; Bazel can't consume that. This file
// closes the loop.
//
// Maintenance: when a service / cli adds a NEW direct dependency, add an
// underscore import here, then run:
//
//	cd tools/bazel-deps
//	GOWORK=off go mod tidy
//
// CI verifies this stays in sync (the diff between this go.sum and a fresh
// `go mod tidy` must be empty).
//
// This file is NOT included in any service / CLI binary — it lives in its
// own module and is built by nobody at runtime.
package bazeldeps

import (
	// === portal-api / mcp-registry / skills-registry shared ===
	_ "github.com/google/uuid"
	_ "github.com/jackc/pgx/v5"
	_ "github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/labstack/echo/v4"
	_ "github.com/labstack/echo/v4/middleware"

	// === MinIO object storage (portal-api + skills-registry + go-common) ===
	_ "github.com/minio/minio-go/v7"
	_ "github.com/minio/minio-go/v7/pkg/credentials"

	// === kai CLI ===
	_ "github.com/pelletier/go-toml/v2"
	_ "github.com/spf13/cobra"

	// === Lint pipeline (//tools/lint:nogo) ===
	// nogo analyzers from golang.org/x/tools/go/analysis/passes. Kept as
	// underscore imports so gazelle generates @org_golang_x_tools repo
	// entries that //tools/lint:nogo can depend on.
	//
	// golangci-lint itself is fetched as a pre-built tarball via MODULE.bazel
	// http_archive — its huge transitive Go graph stays out of this aggregator.
	_ "golang.org/x/tools/go/analysis/passes/printf"
	_ "golang.org/x/tools/go/analysis/passes/shadow"
)

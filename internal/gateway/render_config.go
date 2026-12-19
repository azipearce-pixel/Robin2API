package gateway

// This file intentionally replaces a legacy Render callback-import implementation.
// Google OAuth callback URLs contain short-lived, single-use authorization codes and
// cannot restore an account after a later Render restart. The supported Render Free
// recovery path is the Refresh Token bundle implemented by internal/store/recovery.go.
// Keeping this package file also ensures older GitHub forks overwrite the stale
// render_config.go that referenced OAuth fields and helpers no longer present here.

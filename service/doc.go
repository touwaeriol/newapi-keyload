// Package service holds business logic between controllers and models:
//
//   - accounts and permissions (Casbin)
//   - site adapters (sites/new-api, sites/mangoglow), base_url rule parsing, template merging
//   - push engine, push/sync logs, scheduled sync (gocron), overview
//
// See docs/architecture.md for the module split.
package service

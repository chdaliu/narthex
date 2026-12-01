package main

import "embed"

// managerAssets holds the connection-manager UI and the small script
// injected into the dashboard page. The dashboard itself comes from the
// shared narthex/web package so both frontends stay identical.
//
//go:embed all:frontend/dist
var managerAssets embed.FS

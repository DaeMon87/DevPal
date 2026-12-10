//go:build run_as_local

package main

import "os"

// Local builds (go build -tags run_as_local) read config from ./config/local.
// An explicitly set DEVPAL_CONFIG_DIR still wins.
func init() {
	if _, set := os.LookupEnv("DEVPAL_CONFIG_DIR"); !set {
		_ = os.Setenv("DEVPAL_CONFIG_DIR", "./config/local")
	}
}

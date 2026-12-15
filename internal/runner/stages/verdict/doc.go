// Package verdict is the run's last stage. It measures the evidence, applies
// the verdict rules to every criterion and to the run, and builds
// run-result.json.
//
// The rules live in internal/core/verdict; this package gathers the facts
// they read: the measured files, each attempt's window, and whether that
// window saw an uncaught page error or a 5xx from the app.
package verdict

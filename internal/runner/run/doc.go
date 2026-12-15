// Package run is fc-runner's run workflow: it drives the stages in order,
// streams events to fcx, stops starting new work when the budget runs out,
// and always ends with run-result.json.
package run

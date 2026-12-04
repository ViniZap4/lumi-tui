//go:build race

package ui

// raceEnabled: the race detector slows rendering several times over,
// so wall-clock budgets are not asserted under it.
const raceEnabled = true

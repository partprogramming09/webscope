//go:build race

package code

// raceFactor stretches wall-clock bounds of hostile-input tests: -race makes these scans about 20x slower.
const raceFactor = 5

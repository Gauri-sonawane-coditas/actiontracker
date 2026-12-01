//go:build race

package ingest

// raceEnabled is true under -race, which slows code 5-10x; timing tests skip themselves.
const raceEnabled = true

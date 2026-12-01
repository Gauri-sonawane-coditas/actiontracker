//go:build race

package list

// raceEnabled is true under -race, which slows code 5-10x; timing tests skip themselves.
const raceEnabled = true

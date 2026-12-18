// Package stats derives matches, rounds and per-player statistics from the
// stored log lines (cs2-tui/PLAN.md §1 "Afleiding"). Nothing is counted
// separately: Build always starts from the full, deduplicated line list.
// The counting rules are documented in internal/logline/testdata/README.md.
package stats

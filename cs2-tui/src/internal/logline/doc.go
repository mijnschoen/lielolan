// Package logline parses CS2 server log lines (file format and HTTP
// logaddress format) into typed events. See cs2-tui/PLAN.md, step 1, and
// cs2-tui/docs/ONDERZOEK.md §3–4.
//
// ParseLine never fails on a line with a valid prefix: unrecognised text
// becomes Unknown. Multi-line round_stats JSON blocks arrive as
// JSONFragment events and are assembled by a RoundStatsAssembler.
package logline

// Package export writes the statistics as CSV files and as a group-chat
// summary (cs2-tui/PLAN.md §1 "Export").
//
// CSV conventions (so Dutch Excel opens the files with a double click):
// UTF-8 with BOM (Excel otherwise reads ANSI and breaks é/ë), ';' as separator
// (the list separator of the Dutch locale), decimal comma ("112,25"), dates as
// "2026-12-19 20:02", CRLF line ends (encoding/csv with UseCRLF).
package export

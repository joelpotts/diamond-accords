// Package weekend runs the offseason's steps against the database: the
// Audit (E18.4) and the Reveal (E19.6). The computations are the pure
// internal/offseason; this package reads their inputs and writes their
// results in one transaction.
package weekend

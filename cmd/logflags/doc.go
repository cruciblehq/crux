// Package logflags holds the command line flags that set how a Crucible
// program logs.
//
// crux, cruxd, and cruxw take the same flags. A program embeds [Flags] in its
// command line, and converts them to [crex.LogOptions], which holds the same
// fields, to start its log. cruxd passes its own flags on to each cruxw it
// starts ([Flags.Args]), so a companion logs as its agent does.
package logflags

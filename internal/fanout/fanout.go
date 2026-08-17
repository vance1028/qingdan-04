// Package fanout runs pieces of work that do not depend on each other at the same
// time and collects one result per piece.
//
// The arrangement is: start one goroutine per piece, wait for all of them, then read
// what they left behind. That order only works because the channel they report on has
// room for every piece up front - a send into a channel with room does not wait for
// anybody, so every goroutine can finish and the wait can come back. Give the channel
// no room and the same arrangement stops dead: the first send waits for a reader,
// the reader is on the other side of a wait that is waiting for the sender, and
// nothing moves again. The results are sorted by name before they are handed back, so
// what a caller sees does not depend on which goroutine happened to finish first.
package fanout

import (
	"sort"
	"sync"
)

// Job is one piece of work that can run on its own.
type Job struct {
	// Name is what the piece of work is called; results are sorted by it.
	Name string
	// Work does the piece of work and hands back a note plus a failure.
	Work func() (string, error)
}

// Piece is what one job left behind.
type Piece struct {
	// Name is the job's name.
	Name string
	// Note is what the job had to say.
	Note string
	// Err is how the job failed, or nil.
	Err error
}

// Ok reports whether the piece came back without a failure.
func (p Piece) Ok() bool {
	return p.Err == nil
}

// Run runs every job at once and hands back one piece per job, sorted by name.
//
// The channel is given room for every piece before any goroutine starts, so no send
// ever waits; that is what makes it safe to wait for all the goroutines first and
// read afterwards.
func Run(jobs []Job) []Piece {
	if len(jobs) == 0 {
		return nil
	}
	pieces := make(chan Piece, len(jobs))
	var wg sync.WaitGroup
	for _, job := range jobs {
		wg.Add(1)
		go func(one Job) {
			defer wg.Done()
			note, err := one.Work()
			pieces <- Piece{Name: one.Name, Note: note, Err: err}
		}(job)
	}
	wg.Wait()
	close(pieces)

	out := make([]Piece, 0, len(jobs))
	for one := range pieces {
		out = append(out, one)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// First is the first failure among the pieces, in the order the pieces are sorted, or
// nil where every piece came back clean.
func First(pieces []Piece) error {
	for _, one := range pieces {
		if one.Err != nil {
			return one.Err
		}
	}
	return nil
}

// Failed counts the pieces that came back with a failure.
func Failed(pieces []Piece) int {
	n := 0
	for _, one := range pieces {
		if one.Err != nil {
			n++
		}
	}
	return n
}

// Notes lists the notes of the pieces that came back clean, in sorted order.
func Notes(pieces []Piece) []string {
	out := make([]string, 0, len(pieces))
	for _, one := range pieces {
		if one.Err == nil && one.Note != "" {
			out = append(out, one.Note)
		}
	}
	return out
}

// Names lists every piece's name, in sorted order.
func Names(pieces []Piece) []string {
	out := make([]string, 0, len(pieces))
	for _, one := range pieces {
		out = append(out, one.Name)
	}
	return out
}

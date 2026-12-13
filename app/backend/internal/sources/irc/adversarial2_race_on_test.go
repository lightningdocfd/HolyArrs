//go:build race

package irc

// slowdown scales wall clock limits, because the race detector makes the
// regular expression engine many times slower.
const slowdown = 12

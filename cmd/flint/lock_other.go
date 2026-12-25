//go:build !unix

package main

// occupy does nothing where the system has no such lock: stop the server yourself before a restore.
func occupy(string) (release func(), err error) { return func() {}, nil }

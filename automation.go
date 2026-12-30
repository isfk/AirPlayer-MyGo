//go:build !mygo_noinspector

package main

// The automation plugin lets end-to-end tests drive a development build over
// a local socket. Release builds (-tags mygo_noinspector) exclude both.
import _ "github.com/egoist/mygo/plugins/automation"

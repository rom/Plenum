//go:build darwin

package main

// rssUnit: getrusage reports ru_maxrss in bytes on macOS.
const rssUnit = 1

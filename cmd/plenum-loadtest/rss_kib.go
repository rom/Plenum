//go:build unix && !darwin

package main

// rssUnit: getrusage reports ru_maxrss in KiB on Linux and the BSDs.
const rssUnit = 1024

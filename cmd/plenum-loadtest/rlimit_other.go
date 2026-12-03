//go:build !unix

package main

func raiseFileLimit() uint64 { return 0 }

func processUsage() (float64, int64) { return 0, 0 }

func openFDs() int64 { return -1 }

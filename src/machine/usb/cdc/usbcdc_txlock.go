//go:build !exec.multicore

package cdc

func lockTx() bool { return false }

func unlockTx(locked bool) {}

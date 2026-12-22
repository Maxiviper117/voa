package threadid

import "syscall"

// Current returns the Linux thread ID of the calling OS thread.
func Current() int { return syscall.Gettid() }

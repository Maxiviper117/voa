package threadid

import "syscall"

func Current() int { return syscall.Gettid() }

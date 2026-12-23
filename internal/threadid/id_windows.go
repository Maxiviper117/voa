package threadid

/*
#include <windows.h>
*/
import "C"

// Current returns the Windows thread ID of the calling OS thread.
func Current() int { return int(C.GetCurrentThreadId()) }

package threadid

/*
#include <windows.h>
*/
import "C"

func Current() int { return int(C.GetCurrentThreadId()) }

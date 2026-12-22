package wv

import "syscall"

// Numbers with a fraction travel in a different register. SyscallN copies the first four
// arguments into both kinds of register on 64-bit Windows, so the raw bits arrive intact.
func callFloat(o obj, i int, bits uintptr) { _ = syscall.Errno(0); call(o, i, bits) }

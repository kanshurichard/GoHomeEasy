package main

import "golang.org/x/sys/unix"

func kernelMachine() string {
	var u unix.Utsname
	if unix.Uname(&u) != nil {
		return ""
	}
	return unix.ByteSliceToString(u.Machine[:])
}
func spaceFor(dir string, bytes int64) bool {
	var stat unix.Statfs_t
	if unix.Statfs(dir, &stat) != nil {
		return false
	}
	return uint64(stat.Bavail)*uint64(stat.Bsize) > uint64(bytes)+(8<<20)
}

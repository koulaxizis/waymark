package pres

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

// procParents lists running processes as pid → parent pid. A parent id can
// belong to a process that has ended (soffice.exe exits after it starts
// soffice.bin); the link still holds for the tree.
func procParents() map[int]int {
	m := map[int]int{}
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return m
	}
	defer windows.CloseHandle(snap)
	var e windows.ProcessEntry32
	e.Size = uint32(unsafe.Sizeof(e))
	for err = windows.Process32First(snap, &e); err == nil; err = windows.Process32Next(snap, &e) {
		m[int(e.ProcessID)] = int(e.ParentProcessID)
	}
	return m
}

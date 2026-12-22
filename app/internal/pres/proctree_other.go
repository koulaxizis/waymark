//go:build !windows

package pres

import (
	"os"
	"os/exec"
	"strconv"
	"strings"
)

// procParents lists running processes as pid → parent pid: from /proc on
// Linux, from ps elsewhere.
func procParents() map[int]int {
	m := map[int]int{}
	if ents, err := os.ReadDir("/proc"); err == nil {
		for _, e := range ents {
			pid, err := strconv.Atoi(e.Name())
			if err != nil {
				continue
			}
			b, err := os.ReadFile("/proc/" + e.Name() + "/stat")
			if err != nil {
				continue
			}
			// pid (comm) state ppid ...; comm may hold spaces and brackets.
			s := string(b)
			i := strings.LastIndexByte(s, ')')
			if i < 0 {
				continue
			}
			f := strings.Fields(s[i+1:])
			if len(f) > 1 {
				if pp, err := strconv.Atoi(f[1]); err == nil {
					m[pid] = pp
				}
			}
		}
		if len(m) > 0 {
			return m
		}
	}
	out, err := exec.Command("ps", "-Ao", "pid=,ppid=").Output()
	if err != nil {
		return m
	}
	for _, ln := range strings.Split(string(out), "\n") {
		f := strings.Fields(ln)
		if len(f) == 2 {
			p, e1 := strconv.Atoi(f[0])
			pp, e2 := strconv.Atoi(f[1])
			if e1 == nil && e2 == nil {
				m[p] = pp
			}
		}
	}
	return m
}

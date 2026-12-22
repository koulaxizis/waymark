package pres

// treeOf returns pid followed by all its descendants, found in a table of
// pid → parent pid. Launchers such as soffice start the real program as a
// child, so the window belongs to a child, not to the pid we started.
func treeOf(pid int, parents map[int]int) []int {
	if pid <= 0 {
		return nil
	}
	out := []int{pid}
	for i := 0; i < len(out); i++ {
		for c, p := range parents {
			if p == out[i] && c != pid {
				out = append(out, c)
			}
		}
	}
	return out
}

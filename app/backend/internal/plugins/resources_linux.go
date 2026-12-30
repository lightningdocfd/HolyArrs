package plugins

import (
	"bufio"
	"os"
	"runtime"
	"strconv"
	"strings"
	"syscall"
)

// readHostTotals reads this server's memory, CPUs and open files.
func readHostTotals() hostTotals {
	h := hostTotals{CPUs: runtime.NumCPU()}
	var files syscall.Rlimit
	if syscall.Getrlimit(syscall.RLIMIT_NOFILE, &files) == nil && files.Max < 1<<30 {
		h.OpenFiles = int(files.Max) // only root may go above it; more is no limit
	}
	f, err := os.Open("/proc/meminfo")
	if err != nil {
		return h
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if rest, ok := strings.CutPrefix(sc.Text(), "MemTotal:"); ok {
			kb, _ := strconv.Atoi(strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(rest), "kB")))
			h.MemoryMiB = kb / 1024
		}
	}
	return h
}

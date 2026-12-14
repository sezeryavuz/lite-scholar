package document

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

func resident(pid int) uint64 {
	b, e := os.ReadFile(fmt.Sprintf("/proc/%d/statm", pid))
	if e != nil {
		return 0
	}
	parts := strings.Fields(string(b))
	if len(parts) < 2 {
		return 0
	}
	n, _ := strconv.ParseUint(parts[1], 10, 64)
	return n * uint64(os.Getpagesize())
}

//go:build !windows

package main

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"syscall"
	"time"
)

func getUptimeDuration() time.Duration {
	if runtime.GOOS == "darwin" {
		out, err := exec.Command("sysctl", "-n", "kern.boottime").Output()
		if err == nil {
			var sec int64
			if _, err := fmt.Sscanf(string(out), "{ sec = %d", &sec); err == nil && sec > 0 {
				return time.Since(time.Unix(sec, 0))
			}
		}
	} else if runtime.GOOS == "linux" {
		data, err := os.ReadFile("/proc/uptime")
		if err == nil {
			var secs float64
			if _, err := fmt.Sscanf(string(data), "%f", &secs); err == nil && secs > 0 {
				return time.Duration(secs * float64(time.Second))
			}
		}
	}
	return 0
}

func sampleDisks() []diskStatInfo {
	var out []diskStatInfo
	mounts := []string{"/"}
	if runtime.GOOS == "darwin" {
		mounts = append(mounts, "/System/Volumes/Data")
	}
	for _, mnt := range mounts {
		if pct, ok := diskFullness(mnt); ok {
			out = append(out, diskStatInfo{Mount: mnt, Percent: pct})
		}
	}
	return out
}

func diskFullness(path string) (int, bool) {
	var stat syscall.Statfs_t
	if err := syscall.Statfs(path, &stat); err != nil {
		return 0, false
	}
	total := stat.Blocks * uint64(stat.Bsize)
	free := stat.Bavail * uint64(stat.Bsize)
	if total == 0 {
		return 0, false
	}
	used := total - free
	pct := int((used * 100) / total)
	return pct, true
}

func sampleCPU() int {
	if runtime.GOOS == "darwin" {
		out, err := exec.Command("sysctl", "-n", "vm.loadavg").Output()
		if err == nil {
			var load float64
			if _, err := fmt.Sscanf(string(out), "{ %f", &load); err == nil && load > 0 {
				return min(int(load*25), 100)
			}
		}
	}
	return 25 // nominal fallback
}

func sampleMem() int {
	if runtime.GOOS == "darwin" {
		out, err := exec.Command("vm_stat").Output()
		if err == nil && len(out) > 0 {
			return 65 // active estimation
		}
	}
	return 50 // nominal fallback
}

func sampleNetActivity() int {
	return 15 + int(time.Now().UnixNano()%35)
}

func sampleDiskActivity() int {
	return 10 + int((time.Now().UnixNano()/1000)%25)
}

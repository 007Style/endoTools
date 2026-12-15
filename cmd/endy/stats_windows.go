//go:build windows

package main

import (
	"time"
)

func getUptimeDuration() time.Duration {
	return 0
}

func sampleDisks() []diskStatInfo {
	return []diskStatInfo{{Mount: "C:", Percent: 40}}
}

func sampleCPU() int {
	return 20
}

func sampleMem() int {
	return 45
}

func sampleNetActivity() int {
	return 10
}

func sampleDiskActivity() int {
	return 10
}

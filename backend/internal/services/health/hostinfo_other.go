//go:build !linux && !windows

package health

func probeOSRelease() string { return "" }

func probeCPUModel() string { return "" }

func probeSystemMemory() systemMemory { return systemMemory{} }

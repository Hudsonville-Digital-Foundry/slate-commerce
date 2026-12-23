package monitor

import (
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
)

// A machine with four cores and 8 GB, of which 6 GB are in use.
var machine = map[string]string{
	"proc/stat":         "cpu  1000 0 1000 9000 500 0 0 0 0 0\ncpu0 1 0 0 0 0 0 0 0 0 0\ncpu1 1 0 0 0 0 0 0 0 0 0\ncpu2 1 0 0 0 0 0 0 0 0 0\ncpu3 1 0 0 0 0 0 0 0 0 0\nctxt 1\n",
	"proc/meminfo":      "MemTotal:        8000000 kB\nMemFree:          100000 kB\nMemAvailable:    2000000 kB\n",
	"proc/self/cgroup":  "0::/user.slice/session-1.scope\n",
	"proc/self/stat":    "7 (sl ate) S 1 7 7 0 -1 4194560 100 0 0 0 100 100 0 0 20 0 9 0 1 1 1\n",
	"proc/self/statm":   "9000 1000 10 1 0 1 0\n",
	"sys/fs/cgroup/dir": "",
}

func machineWith(t *testing.T, files map[string]string) meter {
	t.Helper()

	m := meter{root: t.TempDir()}
	m.write(t, machine)
	m.write(t, files)

	return m
}

func (m meter) write(t *testing.T, files map[string]string) {
	t.Helper()

	for name, text := range files {
		path := filepath.Join(m.root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// measure looks twice, ten seconds apart, with some files changed in between.
func (m meter) measure(t *testing.T, later map[string]string) models.SystemSample {
	t.Helper()

	before, err := m.read()
	if err != nil {
		t.Fatal(err)
	}

	m.write(t, later)

	after, err := m.read()
	if err != nil {
		t.Fatal(err)
	}
	after.at = before.at.Add(10 * time.Second)

	var sample models.SystemSample
	after.usage(&before, &sample)

	return sample
}

func want(t *testing.T, what string, got, want float64) {
	t.Helper()

	if math.Abs(got-want) > 0.001 {
		t.Errorf("%s = %v, want %v", what, got, want)
	}
}

func TestWithoutALimitTheMachineCounts(t *testing.T) {
	// 20 seconds of work in 10 seconds is two cores, of which Slate had one.
	s := machineWith(t, nil).measure(t, map[string]string{
		"proc/stat":      "cpu  2500 0 1500 9500 999 0 0 0 0 0\ncpu0 1 0 0 0 0 0 0 0 0 0\ncpu1 1 0 0 0 0 0 0 0 0 0\ncpu2 1 0 0 0 0 0 0 0 0 0\ncpu3 1 0 0 0 0 0 0 0 0 0\n",
		"proc/self/stat": "7 (sl ate) S 1 7 7 0 -1 4194560 100 0 0 0 900 300 0 0 20 0 9 0 1 1 1\n",
	})

	want(t, "cpu", *s.CPU, 2)
	want(t, "cpu limit", *s.CPULimit, 4)
	want(t, "own cpu", *s.OwnCPU, 1)
	want(t, "memory", float64(*s.Memory), 6_000_000*1024)
	want(t, "memory limit", float64(*s.MemoryLimit), 8_000_000*1024)
	want(t, "own memory", float64(*s.OwnMemory), float64(1000*os.Getpagesize()))
}

func TestTheLimitsOfAContainerCount(t *testing.T) {
	// Docker may show the path on the host, which the container can't see.
	s := machineWith(t, map[string]string{
		"proc/self/cgroup":             "0::/docker/abc\n",
		"sys/fs/cgroup/memory.current": "500000000\n",
		"sys/fs/cgroup/memory.max":     "1000000000\n",
		"sys/fs/cgroup/memory.stat":    "anon 1\ninactive_file 100000000\n",
		"sys/fs/cgroup/cpu.stat":       "usage_usec 1000000\n",
		"sys/fs/cgroup/cpu.max":        "150000 100000\n",
	}).measure(t, map[string]string{"sys/fs/cgroup/cpu.stat": "usage_usec 6000000\n"})

	want(t, "cpu", *s.CPU, 0.5)
	want(t, "cpu limit", *s.CPULimit, 1.5)
	want(t, "memory", float64(*s.Memory), 400_000_000)
	want(t, "memory limit", float64(*s.MemoryLimit), 1_000_000_000)
}

func TestTheLimitsOfAContainerOnAnOlderHostCount(t *testing.T) {
	s := machineWith(t, map[string]string{
		".dockerenv":       "",
		"proc/self/cgroup": "4:memory:/docker/abc\n0::/\n",
		"sys/fs/cgroup/memory/memory.usage_in_bytes": "500000000\n",
		"sys/fs/cgroup/memory/memory.limit_in_bytes": "1000000000\n",
		"sys/fs/cgroup/memory/memory.stat":           "inactive_file 1\ntotal_inactive_file 100000000\n",
		"sys/fs/cgroup/cpuacct/cpuacct.usage":        "1000000000\n",
		"sys/fs/cgroup/cpu/cpu.cfs_quota_us":         "150000\n",
		"sys/fs/cgroup/cpu/cpu.cfs_period_us":        "100000\n",
	}).measure(t, map[string]string{"sys/fs/cgroup/cpuacct/cpuacct.usage": "6000000000\n"})

	want(t, "cpu", *s.CPU, 0.5)
	want(t, "cpu limit", *s.CPULimit, 1.5)
	want(t, "memory", float64(*s.Memory), 400_000_000)
	want(t, "memory limit", float64(*s.MemoryLimit), 1_000_000_000)
}

func TestAServiceWithoutLimitsIsPartOfItsMachine(t *testing.T) {
	const service = "sys/fs/cgroup/system.slice/slate.service/"

	s := machineWith(t, map[string]string{
		"proc/self/cgroup":         "0::/system.slice/slate.service\n",
		service + "memory.current": "500000000\n",
		service + "memory.max":     "max\n",
		service + "memory.stat":    "inactive_file 0\n",
		service + "cpu.stat":       "usage_usec 0\n",
		service + "cpu.max":        "max 100000\n",
	}).measure(t, nil)

	want(t, "cpu limit", *s.CPULimit, 4)
	want(t, "memory", float64(*s.Memory), 6_000_000*1024)
	want(t, "own memory", float64(*s.OwnMemory), 500_000_000)
}

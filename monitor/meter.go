package monitor

import (
	"bufio"
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
)

// Linux reports these times in hundredths of a second on every processor...
const clockTick = 10 * time.Millisecond

// meter reads what Linux says about a machine and about Slate's share of it.
type meter struct{ root string }

// counters are one look at the meter. The times only ever grow, so usage is
// the difference between two of them.
type counters struct {
	at time.Time

	cores         float64
	machineBusy   time.Duration
	machineMemory int64
	machineTotal  int64

	ownBusy   time.Duration
	ownMemory int64

	// Zero means that the container or service has no limit of its own.
	cpuLimit    float64
	memoryLimit int64
}

func (m meter) read() (counters, error) {
	c := counters{at: time.Now()}

	if err := m.readMachine(&c); err != nil {
		return c, err
	}

	if group, ok := m.group(); ok && m.readGroup(group, &c) == nil {
		return c, nil
	}

	if m.readOldGroup(&c) == nil {
		return c, nil
	}

	return c, m.readProcess(&c)
}

func (m meter) readMachine(c *counters) error {
	stat, err := m.file("proc/stat")
	if err != nil {
		return err
	}

	lines := bufio.NewScanner(bytes.NewReader(stat))
	for lines.Scan() {
		fields := strings.Fields(lines.Text())

		if len(fields) < 9 || !strings.HasPrefix(fields[0], "cpu") {
			continue
		}
		if fields[0] != "cpu" {
			c.cores++

			continue
		}

		// Everything but idle (4) and waiting for a disk (5). Time that was
		// stolen by other virtual machines (8) is time this one needed.
		for _, i := range []int{1, 2, 3, 6, 7, 8} {
			c.machineBusy += ticks(fields[i])
		}
	}

	memory, err := m.pairs("proc/meminfo")
	if err != nil {
		return err
	}

	c.machineTotal = memory["MemTotal:"] << 10
	c.machineMemory = c.machineTotal - memory["MemAvailable:"]<<10

	if c.cores == 0 || c.machineTotal == 0 {
		return errors.New("monitor: the machine doesn't say what it has")
	}

	return nil
}

// group finds the control group that is only Slate's: that of its container
// or of its systemd service. Without either, Slate shares one with whoever
// started it.
func (m meter) group() (string, bool) {
	list, err := m.file("proc/self/cgroup")
	if err != nil {
		return "", false
	}

	for line := range strings.Lines(string(list)) {
		path, ok := strings.CutPrefix(strings.TrimSpace(line), "0::")
		if !ok {
			continue
		}

		// Some containers are told their path on the host, which isn't there
		// for them...
		if _, err := os.Stat(filepath.Join(m.root, "sys/fs/cgroup", path)); err != nil {
			path = "/"
		}

		return filepath.Join("sys/fs/cgroup", path), path == "/" || strings.HasSuffix(path, ".service")
	}

	return "", false
}

func (m meter) readGroup(group string, c *counters) error {
	// The top group of a machine that isn't a container has no such file.
	memory, err := m.number(group + "/memory.current")
	if err != nil {
		return err
	}

	details, err := m.pairs(group + "/memory.stat")
	if err != nil {
		return err
	}

	cpu, err := m.pairs(group + "/cpu.stat")
	if err != nil {
		return err
	}

	// Files that Linux keeps in memory only because there is room...
	c.ownMemory = max(memory-details["inactive_file"], 0)
	c.ownBusy = time.Duration(cpu["usage_usec"]) * time.Microsecond

	// Without a limit this says max, which isn't a number.
	if limit, err := m.number(group + "/memory.max"); err == nil {
		c.limitMemory(limit)
	}

	if text, err := m.file(group + "/cpu.max"); err == nil {
		if quota, period, ok := strings.Cut(strings.TrimSpace(string(text)), " "); ok {
			c.limitCPU(quota, period)
		}
	}

	return nil
}

// readOldGroup reads the limits of a container on a host that still has the
// first version of control groups, where each resource has its own folder.
func (m meter) readOldGroup(c *counters) error {
	// The same files on the host itself are about the whole machine...
	if _, err := os.Stat(filepath.Join(m.root, ".dockerenv")); err != nil && os.Getenv("KUBERNETES_SERVICE_HOST") == "" {
		return errors.New("monitor: not in a container")
	}

	const groups = "sys/fs/cgroup/"

	memory, err := m.number(groups + "memory/memory.usage_in_bytes")
	if err != nil {
		return err
	}

	details, err := m.pairs(groups + "memory/memory.stat")
	if err != nil {
		return err
	}

	busy, err := m.number(groups + "cpuacct/cpuacct.usage")
	if err != nil {
		return err
	}

	c.ownMemory, c.ownBusy = max(memory-details["total_inactive_file"], 0), time.Duration(busy)

	if limit, err := m.number(groups + "memory/memory.limit_in_bytes"); err == nil {
		c.limitMemory(limit)
	}

	quota, quotaErr := m.file(groups + "cpu/cpu.cfs_quota_us")
	period, periodErr := m.file(groups + "cpu/cpu.cfs_period_us")
	if quotaErr == nil && periodErr == nil {
		c.limitCPU(strings.TrimSpace(string(quota)), strings.TrimSpace(string(period)))
	}

	return nil
}

func (c *counters) limitMemory(limit int64) {
	if limit > 0 && limit < c.machineTotal {
		c.memoryLimit = limit
	}
}

// limitCPU takes how much time a group may use in each period. No limit is
// written as max or -1.
func (c *counters) limitCPU(quota, period string) {
	allowed, allowedErr := strconv.ParseFloat(quota, 64)
	every, everyErr := strconv.ParseFloat(period, 64)

	if allowedErr == nil && everyErr == nil && allowed > 0 && every > 0 && allowed/every < c.cores {
		c.cpuLimit = allowed / every
	}
}

func (m meter) readProcess(c *counters) error {
	stat, err := m.file("proc/self/stat")
	if err != nil {
		return err
	}

	// The name of the program comes in parentheses and may have spaces...
	fields := strings.Fields(string(stat[bytes.LastIndexByte(stat, ')')+1:]))
	if len(fields) < 13 {
		return errors.New("monitor: unexpected /proc/self/stat")
	}

	c.ownBusy = ticks(fields[11]) + ticks(fields[12])

	statm, err := m.file("proc/self/statm")
	if err != nil {
		return err
	}

	if fields = strings.Fields(string(statm)); len(fields) < 2 {
		return errors.New("monitor: unexpected /proc/self/statm")
	}

	pages, err := strconv.ParseInt(fields[1], 10, 64)
	c.ownMemory = pages * int64(os.Getpagesize())

	return err
}

// usage fills in a sample. What counts is what runs out first: the limit of
// Slate's container if it has one, and otherwise the machine, which Slate
// may share with its database.
func (c counters) usage(previous *counters, sample *models.SystemSample) {
	memory, memoryLimit := c.machineMemory, c.machineTotal
	if c.memoryLimit > 0 {
		memory, memoryLimit = c.ownMemory, c.memoryLimit
	}

	sample.Memory, sample.MemoryLimit, sample.OwnMemory = &memory, &memoryLimit, &c.ownMemory

	cpuLimit := c.cores
	if c.cpuLimit > 0 {
		cpuLimit = c.cpuLimit
	}
	sample.CPULimit = &cpuLimit

	if previous == nil || !c.at.After(previous.at) {
		return
	}

	passed := c.at.Sub(previous.at).Seconds()
	own := max((c.ownBusy-previous.ownBusy).Seconds()/passed, 0)
	cpu := max((c.machineBusy-previous.machineBusy).Seconds()/passed, 0)

	if c.cpuLimit > 0 {
		cpu = own
	}

	cpu = min(cpu, cpuLimit)
	own = min(own, cpuLimit)
	sample.CPU, sample.OwnCPU = &cpu, &own
}

func (m meter) file(path string) ([]byte, error) { return os.ReadFile(filepath.Join(m.root, path)) }

func (m meter) number(path string) (int64, error) {
	text, err := m.file(path)
	if err != nil {
		return 0, err
	}

	return strconv.ParseInt(strings.TrimSpace(string(text)), 10, 64)
}

// pairs reads a file that has a name and a number on each line.
func (m meter) pairs(path string) (map[string]int64, error) {
	text, err := m.file(path)
	if err != nil {
		return nil, err
	}

	found := map[string]int64{}

	for line := range strings.Lines(string(text)) {
		if fields := strings.Fields(line); len(fields) >= 2 {
			if value, err := strconv.ParseInt(fields[1], 10, 64); err == nil {
				found[fields[0]] = value
			}
		}
	}

	return found, nil
}

func ticks(text string) time.Duration {
	count, _ := strconv.ParseInt(text, 10, 64)

	return time.Duration(count) * clockTick
}

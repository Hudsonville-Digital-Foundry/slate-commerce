package models

import (
	"time"

	"go.laravel.com/model"
)

// The kinds of process. A worker is one that doesn't serve the store.
const (
	SystemServer = "server"
	SystemWorker = "worker"
)

// SystemProcess is a server or worker that runs Slate, or did.
type SystemProcess struct {
	model.Model

	ID        int64
	Host      string
	Kind      string
	StartedAt time.Time
	SeenAt    time.Time
}

// SystemSample is what a process and its machine used at some moment. CPU is
// in cores and the rest in bytes. The fields that start with Own are Slate's
// part of it. What couldn't be measured is nil.
type SystemSample struct {
	model.Model

	ID              int64
	SystemProcessID int64
	CPU             *float64
	CPULimit        *float64
	OwnCPU          *float64
	Memory          *int64
	MemoryLimit     *int64
	OwnMemory       *int64
	Disk            *int64
	DiskLimit       *int64
	CreatedAt       time.Time
}

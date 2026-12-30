package models

import (
	"time"

	"go.laravel.com/crypt"
	"go.laravel.com/model"
)

// BackupSettings say when the server makes backups. There is one row, and
// without it nobody has set them up. All stores share it.
type BackupSettings struct {
	model.Model

	ID      int64 `json:"-"`
	Enabled bool  `json:"enabled"`
	// EveryHours is 24 for one a day.
	EveryHours int `json:"every_hours"`
	// Hour is when the first one of the day is made.
	Hour     int    `json:"hour"`
	TimeZone string `json:"time_zone"`
	// Keep is how many stay on the server.
	Keep   int        `json:"keep"`
	NextAt *time.Time `json:"next_at"`
	// DueAt is when the last one was due, or nil when none was yet.
	DueAt *time.Time `json:"-"`
	// ToldAt is when staff heard that something is wrong, until it isn't.
	ToldAt    *time.Time `json:"-"`
	CreatedAt time.Time  `json:"-"`
	UpdatedAt time.Time  `json:"-"`
}

func (BackupSettings) TableName() string { return "backup_settings" }

// BackupPlace is a storage bucket that gets a copy of every backup.
type BackupPlace struct {
	model.Model

	ID int64
	// Folder is where in the bucket they go, or empty.
	Folder string
	// Keep is how many copies stay there, or nil when Slate deletes none.
	Keep      *int
	Settings  crypt.Encrypted[map[string]string]
	CreatedAt time.Time
	UpdatedAt time.Time
}

// Backup is a file that the server made.
type Backup struct {
	model.Model

	ID     int64     `json:"id"`
	Name   string    `json:"name"`
	Size   int64     `json:"size"`
	MadeAt time.Time `json:"made_at"`
	// OnServer is whether the server still has it.
	OnServer  bool      `json:"on_server"`
	CreatedAt time.Time `json:"-"`
	UpdatedAt time.Time `json:"-"`

	Copies []BackupCopy `json:"copies" model:"has_many"`
}

const (
	CopyRunning = "running"
	CopyDone    = "done"
	CopyFailed  = "failed"
	// CopyDeleted is one that made room for newer ones.
	CopyDeleted = "deleted"
)

// BackupCopy is a backup in one of the places.
type BackupCopy struct {
	model.Model

	ID            int64  `json:"-"`
	BackupID      int64  `json:"-"`
	BackupPlaceID int64  `json:"place_id"`
	Status        string `json:"status"`
	// Sent is how many bytes have arrived so far.
	Sent int64 `json:"sent"`
	// Problem says what went wrong, or is empty.
	Problem   string    `json:"problem"`
	CreatedAt time.Time `json:"-"`
	UpdatedAt time.Time `json:"-"`
}

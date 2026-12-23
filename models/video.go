package models

import (
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
)

// The providers of videos that Slate only links to.
const (
	YouTube = "youtube"
	Vimeo   = "vimeo"
)

// Video is a video file that Slate keeps, or a link to one on YouTube or Vimeo.
type Video struct {
	model.Model

	ID int64
	// Path is where the largest version is, or will be once it's converted. It
	// is empty for a link.
	Path string
	// Disk is where the files are, as for StoredImage.
	Disk string
	// Original is the file that was uploaded, until it is converted.
	Original string
	// Source is the address on another website that the video comes from.
	Source string
	// Provider and ExternalID are only set for a link. Key opens a video that
	// Vimeo doesn't list.
	Provider   string
	ExternalID string
	Key        string
	// Sizes are the versions of the video, smallest first. There are none until
	// it's converted.
	Sizes    db.JSON[[]VideoSize]
	Seconds  float64
	PosterID *int64
	// UsedAt is when a product was last known to have the video.
	UsedAt    time.Time
	CreatedAt time.Time
	UpdatedAt time.Time

	Poster     *StoredImage `model:"belongs_to"`
	Conversion *Conversion  `model:"has_one"`
}

type VideoSize struct {
	Width  int `json:"width"`
	Height int `json:"height"`
}

// Ready says whether shoppers can watch the video.
func (v Video) Ready() bool { return v.Provider != "" || len(v.Sizes.V) > 0 }

// VideoState tells staff and other software how far a video is.
type VideoState struct {
	ID int64 `json:"id"`
	// Status is ready, or else the status of its conversion.
	Status   string `json:"status"`
	Progress int    `json:"progress"`
	Problem  string `json:"problem"`
	// Provider is empty for a video that Slate keeps.
	Provider string  `json:"provider"`
	Seconds  float64 `json:"seconds"`
}

const (
	ConversionWaiting = "waiting"
	ConversionRunning = "running"
	ConversionFailed  = "failed"
)

// Conversion is work on a video or an animation that the server does in the
// background. It is deleted when it's done.
type Conversion struct {
	model.Model

	ID            int64
	VideoID       *int64
	StoredImageID *int64
	Status        string
	// Progress goes from 0 to 100.
	Progress int
	// Problem says why it failed, for staff.
	Problem  string
	Attempts int
	// SeenAt is when the server that works on it was last heard of.
	SeenAt    *time.Time
	CreatedAt time.Time
	UpdatedAt time.Time

	Video       *Video       `model:"belongs_to"`
	StoredImage *StoredImage `model:"belongs_to"`
}

package models

import (
	"path"
	"strings"
	"time"

	"go.laravel.com/model"
)

// Download is a file that shoppers get when they buy a variant. It has no
// variant anymore once staff removed it, but whoever bought it keeps it.
type Download struct {
	model.Model

	ID        int64  `json:"id"`
	VariantID *int64 `json:"-"`
	Name      string `json:"name"`
	// Path is where the file is on the private disk. It is empty until an
	// imported file is copied from its Source.
	Path      string    `json:"file"`
	Size      int64     `json:"size"`
	Source    string    `json:"-"`
	Position  int       `json:"-"`
	CreatedAt time.Time `json:"-"`
	UpdatedAt time.Time `json:"-"`
}

// Filename is the name that the file is saved under, which always says what
// kind of file it is.
func (d Download) Filename() string {
	if extension := path.Ext(d.Path); !strings.EqualFold(path.Ext(d.Name), extension) {
		return d.Name + extension
	}

	return d.Name
}

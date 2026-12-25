package resources

import (
	"embed"
	"io/fs"
)

//go:embed views
var files embed.FS

var Views, _ = fs.Sub(files, "views")

//go:embed workers/check-in.js
var CheckInWorker string

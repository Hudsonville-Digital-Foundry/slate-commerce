package videos

import (
	"net/url"
	"regexp"
	"strings"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
)

var (
	youTubeID = regexp.MustCompile(`^[\w-]{11}$`)
	vimeoID   = regexp.MustCompile(`^\d+$`)
	vimeoKey  = regexp.MustCompile(`^[0-9a-f]+$`)
)

// link reads the address of a video on YouTube or Vimeo, in any of the ways
// that people copy it.
func link(address string) (models.Video, bool) {
	parsed, err := url.Parse(strings.TrimSpace(address))
	if err != nil || parsed.Scheme != "https" && parsed.Scheme != "http" {
		return models.Video{}, false
	}

	host := strings.ToLower(parsed.Hostname())
	for _, prefix := range []string{"www.", "m.", "music."} {
		host = strings.TrimPrefix(host, prefix)
	}
	parts := strings.Split(strings.Trim(parsed.Path, "/"), "/")

	switch host {
	case "youtu.be":
		return youTube(parts[0])
	case "youtube.com", "youtube-nocookie.com":
		if parts[0] == "watch" {
			return youTube(parsed.Query().Get("v"))
		}
		if len(parts) > 1 && (parts[0] == "shorts" || parts[0] == "embed" || parts[0] == "live") {
			return youTube(parts[1])
		}
	case "vimeo.com", "player.vimeo.com":
		key := parsed.Query().Get("h")

		for i, part := range parts {
			if vimeoID.MatchString(part) {
				if i+1 < len(parts) {
					key = parts[i+1]
				}
				if !vimeoKey.MatchString(key) {
					key = ""
				}

				return models.Video{Provider: models.Vimeo, ExternalID: part, Key: key}, true
			}
		}
	}

	return models.Video{}, false
}

func youTube(id string) (models.Video, bool) {
	return models.Video{Provider: models.YouTube, ExternalID: id}, youTubeID.MatchString(id)
}

// IsLink reports whether an address is a video on YouTube or Vimeo.
func IsLink(address string) bool {
	_, ok := link(address)

	return ok
}

// page is where people watch a linked video.
func page(v models.Video) string {
	if v.Provider == models.YouTube {
		return "https://www.youtube.com/watch?v=" + v.ExternalID
	}

	if v.Key != "" {
		return "https://vimeo.com/" + v.ExternalID + "/" + v.Key
	}

	return "https://vimeo.com/" + v.ExternalID
}

// Player is the address of a linked video for an iframe. It starts right away,
// because shoppers have clicked on the cover, and doesn't follow them around.
func Player(v models.Video) string {
	if v.Provider == models.YouTube {
		return "https://www.youtube-nocookie.com/embed/" + v.ExternalID + "?autoplay=1&rel=0"
	}

	address := "https://player.vimeo.com/video/" + v.ExternalID + "?autoplay=1&dnt=1"
	if v.Key != "" {
		address += "&h=" + v.Key
	}

	return address
}

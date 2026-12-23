package images

import (
	"bytes"
	"encoding/binary"
	"errors"
	"hash/crc32"
)

// ErrDamaged is for an image whose parts can't be told apart, so that nobody
// knows what else is in it.
var ErrDamaged = errors.New("the image is damaged")

const (
	exifHeader   = "Exif\x00\x00"
	pngSignature = "\x89PNG\r\n\x1a\n"
)

// clean removes what cameras and editors wrote in an image about where, when
// and by whom it was made. The picture isn't compressed again, and it keeps
// its color profile and which side is up. GIF and AVIF files stay as they are.
func clean(contents []byte) ([]byte, error) {
	switch {
	case bytes.HasPrefix(contents, []byte("\xff\xd8")):
		return cleanJPEG(contents)
	case bytes.HasPrefix(contents, []byte(pngSignature)):
		return cleanPNG(contents)
	case len(contents) >= 12 && string(contents[:4]) == "RIFF" && string(contents[8:12]) == "WEBP":
		return cleanWebP(contents)
	}

	return contents, nil
}

func cleanJPEG(contents []byte) ([]byte, error) {
	cleaned := bytes.Clone(contents[:2])
	rest := contents[2:]
	turned := false

	for {
		if len(rest) < 2 || rest[0] != 0xff {
			return nil, ErrDamaged
		}

		marker := rest[1]
		if marker == 0xff {
			rest = rest[1:]

			continue
		}
		// Phones put more pictures and even videos after the end, each with its
		// own location...
		if marker == 0xd9 {
			return append(cleaned, 0xff, 0xd9), nil
		}

		if len(rest) < 4 {
			return nil, ErrDamaged
		}
		size := 2 + int(binary.BigEndian.Uint16(rest[2:]))
		if size < 4 || size > len(rest) {
			return nil, ErrDamaged
		}
		segment, body := rest[:size], rest[4:size]
		rest = rest[size:]

		if exif, ok := bytes.CutPrefix(body, []byte(exifHeader)); ok && marker == 0xe1 && !turned {
			if side := orientation(exif); side > 1 {
				turned = true
				body := append([]byte(exifHeader), exifWith(side)...)
				cleaned = append(cleaned, 0xff, 0xe1)
				cleaned = binary.BigEndian.AppendUint16(cleaned, uint16(len(body)+2))
				cleaned = append(cleaned, body...)
			}
		}

		if keepsJPEG(marker, body) {
			cleaned = append(cleaned, segment...)
		}

		// The compressed picture follows, up to the next marker...
		if marker == 0xda {
			end := pictureEnd(rest)
			cleaned = append(cleaned, rest[:end]...)
			rest = rest[end:]

			// Browsers also show a picture whose last part is missing...
			if len(rest) == 0 {
				return cleaned, nil
			}
		}
	}
}

// keepsJPEG keeps everything but comments and the segments that applications
// add. Of those, a few say how to read the colors.
func keepsJPEG(marker byte, body []byte) bool {
	switch {
	case marker == 0xe0, marker == 0xee:
		return true
	case marker == 0xe2:
		return bytes.HasPrefix(body, []byte("ICC_PROFILE\x00"))
	}

	return marker != 0xfe && (marker < 0xe0 || marker > 0xef)
}

func pictureEnd(data []byte) int {
	for i := 0; i+1 < len(data); i++ {
		if next := data[i+1]; data[i] == 0xff && next != 0 && next != 0xff && (next < 0xd0 || next > 0xd7) {
			return i
		}
	}

	return len(data)
}

func cleanPNG(contents []byte) ([]byte, error) {
	cleaned := []byte(pngSignature)
	rest := contents[len(pngSignature):]

	for {
		if len(rest) < 12 {
			return nil, ErrDamaged
		}
		size := int64(binary.BigEndian.Uint32(rest)) + 12
		if size > int64(len(rest)) {
			return nil, ErrDamaged
		}
		kind, chunk := string(rest[4:8]), rest[:size]
		rest = rest[size:]

		switch kind {
		case "tEXt", "zTXt", "iTXt", "tIME":
		case "eXIf":
			if side := orientation(chunk[8 : size-4]); side > 1 {
				exif := append([]byte("eXIf"), exifWith(side)...)
				cleaned = binary.BigEndian.AppendUint32(cleaned, uint32(len(exif)-4))
				cleaned = append(cleaned, exif...)
				cleaned = binary.BigEndian.AppendUint32(cleaned, crc32.ChecksumIEEE(exif))
			}
		case "IEND":
			return append(cleaned, chunk...), nil
		default:
			cleaned = append(cleaned, chunk...)
		}
	}
}

func cleanWebP(contents []byte) ([]byte, error) {
	const hasEXIF, hasXMP = 0x08, 0x04

	end := int64(binary.LittleEndian.Uint32(contents[4:])) + 8
	if end < 12 || end > int64(len(contents)) {
		return nil, ErrDamaged
	}

	cleaned := bytes.Clone(contents[:12])
	flags := -1

	for rest := contents[12:end]; len(rest) > 0; {
		if len(rest) < 8 {
			return nil, ErrDamaged
		}
		length := int64(binary.LittleEndian.Uint32(rest[4:]))
		if 8+length > int64(len(rest)) {
			return nil, ErrDamaged
		}
		// Chunks have an even size, though some programs forget it for the last one...
		size := min(8+length+length%2, int64(len(rest)))
		kind, body, chunk := string(rest[:4]), rest[8:8+length], rest[:size]
		rest = rest[size:]

		switch kind {
		case "XMP ":
		case "EXIF":
			side := orientation(bytes.TrimPrefix(body, []byte(exifHeader)))
			if side > 1 && flags >= 0 && cleaned[flags]&hasEXIF == 0 {
				exif := exifWith(side)
				cleaned = append(cleaned, "EXIF"...)
				cleaned = binary.LittleEndian.AppendUint32(cleaned, uint32(len(exif)))
				cleaned = append(cleaned, exif...)
				cleaned[flags] |= hasEXIF
			}
		case "VP8X":
			if length < 10 {
				return nil, ErrDamaged
			}
			flags = len(cleaned) + 8
			cleaned = append(cleaned, chunk...)
			cleaned[flags] &^= hasEXIF | hasXMP
		default:
			cleaned = append(cleaned, chunk...)
		}
	}

	binary.LittleEndian.PutUint32(cleaned[4:], uint32(len(cleaned)-8))

	return cleaned, nil
}

const orientationTag = 0x0112

// orientation reads which side of a photo is up, from 1 to 8. It is zero when
// the photo doesn't say.
func orientation(exif []byte) uint16 {
	if len(exif) < 8 {
		return 0
	}

	var order binary.ByteOrder
	switch string(exif[:4]) {
	case "II*\x00":
		order = binary.LittleEndian
	case "MM\x00*":
		order = binary.BigEndian
	default:
		return 0
	}

	at := int64(order.Uint32(exif[4:]))
	if at+2 > int64(len(exif)) {
		return 0
	}

	entries := exif[at+2:]
	for range order.Uint16(exif[at:]) {
		if len(entries) < 12 {
			return 0
		}
		if order.Uint16(entries) == orientationTag {
			if side := order.Uint16(entries[8:]); side <= 8 {
				return side
			}

			return 0
		}
		entries = entries[12:]
	}

	return 0
}

// exifWith is metadata that only says which side is up.
func exifWith(side uint16) []byte {
	exif := []byte("MM\x00*\x00\x00\x00\x08\x00\x01")
	exif = binary.BigEndian.AppendUint16(exif, orientationTag)
	exif = append(exif, 0, 3, 0, 0, 0, 1)
	exif = binary.BigEndian.AppendUint16(exif, side)

	return append(exif, 0, 0, 0, 0, 0, 0)
}

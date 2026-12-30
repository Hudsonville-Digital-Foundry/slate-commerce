package branding

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"path"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

// Types are the files that a store can use, by their extension.
var Types = map[string]string{
	".png": "image/png", ".jpg": "image/jpeg", ".webp": "image/webp", ".svg": "image/svg+xml",
	".woff2": "font/woff2", ".woff": "font/woff", ".ttf": "font/ttf", ".otf": "font/otf",
}

// ErrUnusable says that a file isn't an image or a font that browsers can show.
var ErrUnusable = errors.New("this file isn't an image or a font that browsers can show")

// Keep stores a logo, an icon, or a font for the store that ctx is about. It
// goes by what is in the file, because anyone can give it another name.
func Keep(ctx context.Context, kind string, contents []byte) (models.BrandFile, error) {
	extension, variable := imageType(contents), false
	if kind == models.BrandFont {
		extension, variable = fontType(contents)
	}
	if extension == "" {
		return models.BrandFile{}, ErrUnusable
	}

	sum := sha256.Sum256(contents)
	name := hex.EncodeToString(sum[:16]) + extension

	file, _, err := model.UpdateOrCreate[models.BrandFile](ctx,
		db.Values{"store_id": store.From(ctx).ID, "name": name},
		db.Values{"kind": kind, "variable": variable, "contents": contents, "updated_at": date.Now(ctx)})

	return file, err
}

// Find returns the file with a name, and its type.
func Find(ctx context.Context, name string) (models.BrandFile, string, error) {
	file, err := model.Query[models.BrandFile]().WhereEq("name", name).First(ctx)

	return file, Types[path.Ext(file.Name)], err
}

func imageType(contents []byte) string {
	if bytes.HasPrefix(contents, []byte("RIFF")) && len(contents) > 16 && string(contents[8:15]) == "WEBPVP8" {
		return ".webp"
	}

	if _, format, err := image.DecodeConfig(bytes.NewReader(contents)); err == nil {
		return map[string]string{"png": ".png", "jpeg": ".jpg"}[format]
	}

	if isSVG(contents) {
		return ".svg"
	}

	return ""
}

func isSVG(contents []byte) bool {
	decoder := xml.NewDecoder(bytes.NewReader(contents))
	decoder.Strict = false
	root := false

	for {
		token, err := decoder.Token()
		if err != nil {
			return root && err.Error() == "EOF"
		}

		if start, ok := token.(xml.StartElement); ok && !root {
			if !strings.EqualFold(start.Name.Local, "svg") {
				return false
			}
			root = true
		}
	}
}

// fontType also tells whether a font has every weight.
func fontType(contents []byte) (extension string, variable bool) {
	if len(contents) < 64 {
		return "", false
	}

	switch string(contents[:4]) {
	case "wOF2":
		return ".woff2", hasWeights2(contents)
	case "wOFF":
		return ".woff", hasWeights(contents[44:], binary.BigEndian.Uint16(contents[12:]), 20)
	case "\x00\x01\x00\x00", "true":
		return ".ttf", hasWeights(contents[12:], binary.BigEndian.Uint16(contents[4:]), 16)
	case "OTTO":
		return ".otf", hasWeights(contents[12:], binary.BigEndian.Uint16(contents[4:]), 16)
	}

	return "", false
}

// A font with a table called fvar has more than one weight or width.
func hasWeights(tables []byte, count uint16, size int) bool {
	for range count {
		if len(tables) < size {
			return false
		}
		if string(tables[:4]) == "fvar" {
			return true
		}
		tables = tables[size:]
	}

	return false
}

// The tables of WOFF2 have a number instead of a name, and a length of 1 to 5
// bytes. https://www.w3.org/TR/WOFF2/#table_dir_format has both.
func hasWeights2(contents []byte) bool {
	const glyf, loca, fvar, named = 10, 11, 47, 63

	tables := contents[48:]
	skipLength := func() {
		for i := 0; i < 5 && len(tables) > 0; i++ {
			more := tables[0]&0x80 != 0
			tables = tables[1:]
			if !more {
				return
			}
		}
	}

	for range binary.BigEndian.Uint16(contents[12:]) {
		if len(tables) < 6 {
			return false
		}

		tag, version := tables[0]&0x3f, tables[0]>>6
		tables = tables[1:]
		if tag == fvar || tag == named && string(tables[:4]) == "fvar" {
			return true
		}
		if tag == named {
			tables = tables[4:]
		}

		skipLength()
		if transformed := version != 0; (tag == glyf || tag == loca) && version != 3 || tag != glyf && tag != loca && transformed {
			skipLength()
		}
	}

	return false
}

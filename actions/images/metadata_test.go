package images

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"testing"

	"github.com/deepteams/webp"
)

const secret = "GPS 42.8N 85.9W"

func picture() image.Image {
	picture := image.NewNRGBA(image.Rect(0, 0, 40, 20))
	for i := range picture.Pix {
		picture.Pix[i] = byte(i * 7)
	}
	picture.SetNRGBA(0, 0, color.NRGBA{A: 100})

	return picture
}

// camera is metadata that says which side is up and, elsewhere, the secret.
func camera(side uint16) []byte { return append(exifWith(side), secret...) }

func segment(marker byte, body string) []byte {
	return append(binary.BigEndian.AppendUint16([]byte{0xff, marker}, uint16(len(body)+2)), body...)
}

func chunk(kind string, body []byte) []byte {
	named := append([]byte(kind), body...)
	made := append(binary.BigEndian.AppendUint32(nil, uint32(len(body))), named...)

	return binary.BigEndian.AppendUint32(made, crc32.ChecksumIEEE(named))
}

func riff(kind string, body []byte) []byte {
	made := append(binary.LittleEndian.AppendUint32([]byte(kind), uint32(len(body))), body...)
	if len(body)%2 == 1 {
		made = append(made, 0)
	}

	return made
}

// samePixels fails when cleaning changed the picture or left the secret.
func samePixels(t *testing.T, before, after []byte) {
	t.Helper()

	if bytes.Contains(after, []byte("GPS")) {
		t.Fatal("the location is still there")
	}

	want, _, err := image.Decode(bytes.NewReader(before))
	if err != nil {
		t.Fatal(err)
	}
	got, _, err := image.Decode(bytes.NewReader(after))
	if err != nil {
		t.Fatal(err)
	}

	for y := range want.Bounds().Dy() {
		for x := range want.Bounds().Dx() {
			if want.At(x, y) != got.At(x, y) {
				t.Fatalf("the picture changed at %d, %d", x, y)
			}
		}
	}

	again, err := clean(after)
	if err != nil || !bytes.Equal(again, after) {
		t.Fatalf("cleaning twice changes the file: %v", err)
	}
}

func TestCleanJPEG(t *testing.T) {
	var file bytes.Buffer
	if err := jpeg.Encode(&file, picture(), nil); err != nil {
		t.Fatal(err)
	}

	before := bytes.Join([][]byte{
		file.Bytes()[:2], segment(0xe1, exifHeader+string(camera(6))), segment(0xe1, "http://ns.adobe.com/xap/1.0/\x00"+secret),
		segment(0xe2, "ICC_PROFILE\x00\x01\x01profile"), segment(0xe2, "MPF\x00"+secret), segment(0xed, "Photoshop 3.0\x00"+secret),
		segment(0xfe, secret), file.Bytes()[2:], file.Bytes()[:2], []byte("a video, " + secret),
	}, nil)

	after, err := clean(before)
	if err != nil {
		t.Fatal(err)
	}

	samePixels(t, before, after)
	if !bytes.Contains(after, []byte("ICC_PROFILE\x00\x01\x01profile")) || !bytes.Contains(after, append([]byte(exifHeader), exifWith(6)...)) {
		t.Fatal("the colors or the orientation are gone")
	}

	// A photo that is cut off still shows, but one that makes no sense is refused...
	if _, err := clean(before[:len(before)-len(secret)-60]); err != nil {
		t.Fatal(err)
	}
	if _, err := clean([]byte("\xff\xd8\xff\xe1\xff\xffExif")); err != ErrDamaged {
		t.Fatalf("got %v", err)
	}
}

func TestCleanPNG(t *testing.T) {
	var file bytes.Buffer
	if err := png.Encode(&file, picture()); err != nil {
		t.Fatal(err)
	}

	const header = 33
	before := bytes.Join([][]byte{
		file.Bytes()[:header], chunk("gAMA", []byte{0, 0, 0xb1, 0x8f}), chunk("eXIf", camera(8)),
		chunk("iTXt", []byte("XML:com.adobe.xmp\x00\x00\x00\x00\x00"+secret)), chunk("tEXt", []byte("Comment\x00"+secret)),
		file.Bytes()[header:], []byte(secret),
	}, nil)

	after, err := clean(before)
	if err != nil {
		t.Fatal(err)
	}

	samePixels(t, before, after)
	if !bytes.Contains(after, []byte("gAMA")) || !bytes.Contains(after, chunk("eXIf", exifWith(8))) {
		t.Fatal("the colors or the orientation are gone")
	}
}

func TestCleanWebP(t *testing.T) {
	var file bytes.Buffer
	if err := webp.Encode(&file, picture(), &webp.EncoderOptions{Lossless: true}); err != nil {
		t.Fatal(err)
	}

	// Color profile, transparency, camera data and XMP, for 40 by 20 pixels...
	extended := []byte{0x20 | 0x10 | 0x08 | 0x04, 0, 0, 0, 39, 0, 0, 19, 0, 0}
	body := bytes.Join([][]byte{
		riff("VP8X", extended), riff("ICCP", []byte("profile")), file.Bytes()[12:], riff("EXIF", camera(3)), riff("XMP ", []byte(secret)),
	}, nil)
	before := riff("RIFF", append([]byte("WEBP"), body...))

	after, err := clean(before)
	if err != nil {
		t.Fatal(err)
	}

	samePixels(t, before, after)
	if after[20] != 0x20|0x10|0x08 || !bytes.Contains(after, riff("ICCP", []byte("profile"))) || !bytes.HasSuffix(after, riff("EXIF", exifWith(3))) {
		t.Fatalf("the colors or the orientation are gone: %q", after)
	}
}

func TestMoves(t *testing.T) {
	profile := make([]byte, 5000)

	if !moves(append([]byte("RIFF\x00\x00\x00\x00WEBP"), riff("VP8X", []byte{0x22, 0, 0, 0, 0, 0, 0, 0, 0, 0})...), "webp") {
		t.Fatal("an animated WebP counts as still")
	}
	if !moves(bytes.Join([][]byte{[]byte(pngSignature), chunk("iCCP", profile), chunk("acTL", nil), chunk("IDAT", nil)}, nil), "png") {
		t.Fatal("an animated PNG counts as still")
	}
}

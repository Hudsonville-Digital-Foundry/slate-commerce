// Package ffmpeg converts videos and animations with the ffmpeg program.
package ffmpeg

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os/exec"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
)

// ErrUnreadable is for a file that isn't a video, or that is damaged.
var ErrUnreadable = errors.New("ffmpeg can't read the file")

// Playlists can name other files on the server, so only these formats are read...
var input = []string{"-protocol_whitelist", "file", "-format_whitelist", "mov,mp4,m4a,3gp,3g2,mj2,matroska,webm,gif"}

// Available reports whether the server has ffmpeg.
var Available = sync.OnceValue(func() bool {
	for _, program := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(program); err != nil {
			return false
		}
	}

	return true
})

var canToneMap = sync.OnceValue(func() bool {
	filters, err := exec.Command("ffmpeg", "-hide_banner", "-filters").Output()

	return err == nil && bytes.Contains(filters, []byte(" zscale ")) && bytes.Contains(filters, []byte(" tonemap "))
})

// Info is what a video looks like when it plays.
type Info struct {
	Width, Height int
	Seconds       float64
	// HDR colors look washed out unless they are converted.
	HDR bool

	stream int
}

func Probe(ctx context.Context, file string) (Info, error) {
	args := slices.Concat([]string{"-v", "error"}, input, []string{"-show_streams", "-show_format", "-of", "json", "-i", file})

	answer, err := exec.CommandContext(ctx, "ffprobe", args...).Output()
	if ctx.Err() != nil {
		return Info{}, ctx.Err()
	}
	if err != nil {
		return Info{}, errors.Join(ErrUnreadable, describe(err))
	}

	var found struct {
		Streams []struct {
			Index       int
			CodecType   string `json:"codec_type"`
			Width       int
			Height      int
			PixelShape  string `json:"sample_aspect_ratio"`
			Transfer    string `json:"color_transfer"`
			Disposition struct {
				Cover int `json:"attached_pic"`
			}
			SideData []struct{ Rotation float64 } `json:"side_data_list"`
		}
		Format struct{ Duration string }
	}
	if err := json.Unmarshal(answer, &found); err != nil {
		return Info{}, err
	}

	for _, s := range found.Streams {
		if s.CodecType != "video" || s.Disposition.Cover == 1 || s.Width <= 0 || s.Height <= 0 {
			continue
		}

		info := Info{Width: s.Width, Height: s.Height, HDR: s.Transfer == "smpte2084" || s.Transfer == "arib-std-b67", stream: s.Index}
		info.Seconds, _ = strconv.ParseFloat(found.Format.Duration, 64)

		var across, down float64
		if n, _ := fmt.Sscanf(s.PixelShape, "%f:%f", &across, &down); n == 2 && across > 0 && down > 0 {
			info.Width = int(math.Round(float64(info.Width) * across / down))
		}

		for _, side := range s.SideData {
			if int(math.Abs(side.Rotation))%180 == 90 {
				info.Width, info.Height = info.Height, info.Width
			}
		}

		return info, nil
	}

	return Info{}, ErrUnreadable
}

// Output is a file to make, with the size of its picture in pixels.
type Output struct {
	File          string
	Width, Height int
}

// ConvertVideo makes MP4 files that every browser plays, without what the
// camera wrote in the video. It reports its progress from 0 to 100.
func ConvertVideo(ctx context.Context, file string, info Info, outputs []Output, report func(percent int) error) error {
	first := "[0:" + strconv.Itoa(info.stream) + "]"
	if info.HDR && canToneMap() {
		first += "zscale=t=linear:npl=100,format=gbrpf32le,zscale=p=bt709,tonemap=hable:desat=0,zscale=t=bt709:m=bt709:r=tv,"
	}

	args := []string{"-filter_complex", split(first, outputs, ",setsar=1,format=yuv420p")}
	for i, output := range outputs {
		args = append(args,
			"-map", "[v"+strconv.Itoa(i)+"]", "-map", "0:a:0?", "-map_metadata", "-1", "-map_chapters", "-1",
			"-c:v", "libx264", "-preset", "medium", "-crf", "23", "-maxrate", "6M", "-bufsize", "12M", "-fpsmax", "60",
			"-c:a", "aac", "-b:a", "128k", "-ac", "2", "-movflags", "+faststart", "-threads", threads(), "-f", "mp4", output.File)
	}

	return run(ctx, file, args, info.Seconds, report)
}

// ConvertAnimation makes animated WebP files.
func ConvertAnimation(ctx context.Context, file string, info Info, outputs []Output, report func(percent int) error) error {
	args := []string{"-filter_complex", split("[0:"+strconv.Itoa(info.stream)+"]", outputs, "")}
	for i, output := range outputs {
		args = append(args,
			"-map", "[v"+strconv.Itoa(i)+"]", "-c:v", "libwebp_anim", "-quality", "75", "-compression_level", "4", "-loop", "0",
			"-fps_mode", "passthrough", "-threads", threads(), "-f", "webp", output.File)
	}

	return run(ctx, file, args, info.Seconds, report)
}

// SavePoster saves one picture from the first seconds of a video as a JPEG
// file. It skips pictures that say little, such as black ones.
func SavePoster(ctx context.Context, video, file string) error {
	return run(ctx, video, []string{"-vf", "thumbnail=90", "-frames:v", "1", "-q:v", "2", "-f", "image2", "-update", "1", file}, 0, nil)
}

func split(first string, outputs []Output, last string) string {
	graph := first + "split=" + strconv.Itoa(len(outputs))
	for i := range outputs {
		graph += fmt.Sprintf("[s%d]", i)
	}
	for i, output := range outputs {
		graph += fmt.Sprintf(";[s%d]scale=%d:%d:flags=lanczos%s[v%d]", i, output.Width, output.Height, last, i)
	}

	return graph
}

// Half of the processor stays free for shoppers...
func threads() string { return strconv.Itoa(max(1, runtime.NumCPU()/2)) }

func run(ctx context.Context, file string, args []string, seconds float64, report func(percent int) error) error {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)

	// ...and whatever else runs on the server goes first.
	args = slices.Concat(
		[]string{"-n", "19", "ffmpeg", "-nostdin", "-y", "-v", "error", "-progress", "pipe:1", "-filter_complex_threads", threads(), "-threads", threads()},
		input, []string{"-i", file}, args)
	command := exec.CommandContext(ctx, "nice", args...)

	var problems bytes.Buffer
	command.Stderr = &problems

	progress, err := command.StdoutPipe()
	if err != nil {
		return err
	}
	if err := command.Start(); err != nil {
		return err
	}

	for lines := bufio.NewScanner(progress); lines.Scan(); {
		done, ok := strings.CutPrefix(lines.Text(), "out_time_us=")
		if !ok || report == nil || seconds <= 0 {
			continue
		}

		if microseconds, err := strconv.ParseFloat(done, 64); err == nil {
			if err := report(min(100, max(0, int(microseconds/seconds/10_000)))); err != nil {
				cancel(err)
			}
		}
	}

	err = command.Wait()
	if ctx.Err() != nil {
		return context.Cause(ctx)
	}
	if err != nil {
		return errors.Join(ErrUnreadable, fmt.Errorf("%w: %s", err, last(problems.String())))
	}

	return nil
}

func describe(err error) error {
	if failed, ok := errors.AsType[*exec.ExitError](err); ok {
		return fmt.Errorf("%w: %s", err, last(string(failed.Stderr)))
	}

	return err
}

func last(text string) string {
	text = strings.TrimSpace(text)

	return text[max(0, len(text)-1000):]
}

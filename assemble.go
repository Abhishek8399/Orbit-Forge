package main

import (
	"flag"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
)

// Assemble a numbered camera take without a real-time capture clock.
func assembleCLI(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("use assemble FRAMES -audio take.wav -fps 24 -o new.mp4")
	}
	fs := flag.NewFlagSet("assemble", flag.ContinueOnError)
	voice := fs.String("audio", "", "mono or stereo PCM16 WAV at 48000 Hz")
	fps := fs.Int("fps", 24, "frames per second")
	dest := fs.String("o", "", "new MP4")
	if e := fs.Parse(args[1:]); e != nil {
		return e
	}
	if fs.NArg() != 0 || *voice == "" || !strings.EqualFold(filepath.Ext(*dest), ".mp4") || *fps < 1 || *fps > 120 {
		return fmt.Errorf("supply a WAV, fps 1..120 and a new MP4 path")
	}
	if openSoundMovie == nil {
		return fmt.Errorf("H.264 and AAC output need Windows x64 Media Foundation")
	}
	pcm, e := readTake(*voice)
	if e != nil {
		return e
	}
	count := int(math.Ceil(float64(len(pcm)) * float64(*fps) / sampleRate))
	path := func(i int) string { return filepath.Join(args[0], fmt.Sprintf("frame-%06d.png", i)) }
	if _, e := os.Lstat(path(count)); e == nil {
		return fmt.Errorf("WAV ends before extra frame %d, use matching durations", count)
	} else if !os.IsNotExist(e) {
		return e
	}
	tracks := []take{{pcm: pcm, gain: 1}}
	err := publish(*dest, func(tmp string) (err error) {
		var sink soundSink
		var size image.Point
		for i := 0; i < count; i++ {
			f, e := os.Open(path(i))
			if e != nil {
				return e
			}
			cfg, e := png.DecodeConfig(f)
			if e != nil {
				f.Close()
				return fmt.Errorf("%s: %w", path(i), e)
			}
			if e := (Options{Width: cfg.Width, Height: cfg.Height, AA: 1}).validate(); e != nil {
				f.Close()
				return e
			}
			if cfg.Width%2 != 0 || cfg.Height%2 != 0 {
				f.Close()
				return fmt.Errorf("need even PNG dimensions")
			}
			if _, e = f.Seek(0, 0); e != nil {
				f.Close()
				return e
			}
			img, e := png.Decode(f)
			f.Close()
			if e != nil {
				return fmt.Errorf("%s: %w", path(i), e)
			}
			if i == 0 {
				size = img.Bounds().Size()
				sink, e = openSoundMovie(tmp, size.X, size.Y, *fps)
				if e != nil {
					return e
				}
				defer func() {
					if e := sink.Close(); err == nil {
						err = e
					}
				}()
			}
			if img.Bounds().Size() != size {
				return fmt.Errorf("%s: inconsistent frame size", path(i))
			}
			rgba := image.NewRGBA(img.Bounds())
			draw.Draw(rgba, rgba.Bounds(), img, image.Point{}, draw.Src)
			if e = sink.Write(rgba); e != nil {
				return e
			}
			first := sampleAt(i, *fps)
			if e = sink.WritePCM(mixAudio(tracks, first, sampleAt(i+1, *fps), "mix"), first); e != nil {
				return e
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	return report(object{"output": *dest, "frames": count, "fps": *fps, "source_samples": len(pcm)})
}

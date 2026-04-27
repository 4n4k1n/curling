package main

import (
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"time"
)

const (
	W   = 160
	H   = 48
	FPS = 10
)

var palette = []byte(" .,:;i1tfLCG08@")

func luma(r, g, b byte) byte {
	l := (int(r)*299 + int(g)*587 + int(b)*114) / 1000
	return palette[l*(len(palette)-1)/255]
}

func ensureVideo() string {
	for _, candidate := range []string{
		"/app/data/video.mp4",
		"/app/data/video.mp4/video.mp4",
		"video.mp4",
	} {
		if fi, err := os.Stat(candidate); err == nil && !fi.IsDir() {
			log.Printf("using %s", candidate)
			return candidate
		}
	}
	log.Println("video.mp4 missing, generating test pattern")
	cmd := exec.Command("ffmpeg", "-y",
		"-f", "lavfi",
		"-i", fmt.Sprintf("testsrc=size=%dx%d:rate=%d", W*4, H*4, FPS),
		"-t", "10",
		"testpattern.mp4",
	)
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		log.Fatalf("generate test pattern: %v", err)
	}
	return "testpattern.mp4"
}

func streamVideo(w http.ResponseWriter, r *http.Request) {
	log.Printf("new connection from %s", r.RemoteAddr)
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", 500)
		return
	}

	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Transfer-Encoding", "chunked")
	w.Header().Set("Cache-Control", "no-cache")

	src := ensureVideo()
	log.Printf("streaming %s", src)
	ctx := r.Context()

	// hide cursor, clear screen
	fmt.Fprint(w, "\033[?25l\033[2J")
	flusher.Flush()

	frameSize := W * H * 3
	raw := make([]byte, frameSize)

	// pre-build frame buffer: H rows of W chars + \r\n, plus cursor-home prefix
	frameBuf := make([]byte, 0, len("\033[H")+H*(W+2))

	ticker := time.NewTicker(time.Second / FPS)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		default:
		}

		log.Printf("starting ffmpeg on %s", src)
		cmd := exec.CommandContext(ctx, "ffmpeg",
			"-re", "-loglevel", "error",
			"-i", src,
			"-vf", fmt.Sprintf("scale=%d:%d,fps=%d", W, H, FPS),
			"-f", "rawvideo", "-pix_fmt", "rgb24",
			"pipe:1",
		)
		stdout, err := cmd.StdoutPipe()
		if err != nil {
			return
		}
		cmd.Stderr = os.Stderr
		if err := cmd.Start(); err != nil {
			log.Printf("ffmpeg start error: %v", err)
			return
		}

		for {
			_, err := io.ReadFull(stdout, raw)
			if err != nil {
				break
			}

			frameBuf = frameBuf[:0]
			frameBuf = append(frameBuf, "\033[2J\033[H"...)
			for y := 0; y < H; y++ {
				for x := 0; x < W; x++ {
					px := (y*W + x) * 3
					frameBuf = append(frameBuf, luma(raw[px], raw[px+1], raw[px+2]))
				}
				frameBuf = append(frameBuf, '\r', '\n')
			}

			if _, werr := w.Write(frameBuf); werr != nil {
				stdout.Close()
				cmd.Process.Kill()
				cmd.Wait()
				return
			}
			flusher.Flush()

			select {
			case <-ctx.Done():
				stdout.Close()
				cmd.Process.Kill()
				cmd.Wait()
				return
			case <-ticker.C:
			}
		}

		stdout.Close()
		cmd.Wait()
	}
}

func main() {
	ensureVideo()
	http.HandleFunc("/", streamVideo)
	log.Println("listening on :8080")
	log.Fatal(http.ListenAndServe(":8080", nil))
}

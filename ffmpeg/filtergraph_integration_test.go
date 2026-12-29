package ffmpeg_test

import (
	"bytes"
	"context"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/mowshon/moviego/v2/clip"
	"github.com/mowshon/moviego/v2/ffmpeg"
	"github.com/mowshon/moviego/v2/imagex"
	"github.com/mowshon/moviego/v2/internal/genmedia"
)

// runFFmpeg drives ffmpeg with the given args, feeding stdin and returning
// stdout; on failure it reports the stderr tail.
func runFFmpeg(t *testing.T, stdin []byte, args ...string) []byte {
	t.Helper()
	bin, err := ffmpeg.FFmpegPath()
	if err != nil {
		t.Skipf("ffmpeg not available: %v", err)
	}
	cmd := exec.CommandContext(context.Background(), bin, args...)
	cmd.Stdin = bytes.NewReader(stdin)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("ffmpeg %v: %v\n%s", args, err, stderr.String())
	}
	return stdout.Bytes()
}

// TestLut3DEscapedPathRunsThroughFFmpeg is the end-to-end guard for the
// two-level filtergraph escaping: a valid .cube file at a path containing a
// comma, colon, quote and backslash must reach ffmpeg intact through Lut3D's
// filter fragment and run to completion.
func TestLut3DEscapedPathRunsThroughFFmpeg(t *testing.T) {
	if !genmedia.Available() {
		t.Skip("ffmpeg/ffprobe not available")
	}
	if runtime.GOOS == "windows" {
		t.Skip("colon and backslash are not valid in a Windows filename")
	}
	// A 2x2x2 identity LUT is a valid .cube file.
	const cube = "TITLE \"identity\"\n" +
		"LUT_3D_SIZE 2\n" +
		"0 0 0\n1 0 0\n0 1 0\n1 1 0\n" +
		"0 0 1\n1 0 1\n0 1 1\n1 1 1\n"
	lutPath := filepath.Join(t.TempDir(), `a,b:c'd\e.cube`)
	if err := os.WriteFile(lutPath, []byte(cube), 0o600); err != nil {
		t.Fatalf("write cube: %v", err)
	}
	fragment := ffmpeg.Lut3D("0:v", "vout", lutPath)
	runFFmpeg(t, nil,
		"-nostdin", "-loglevel", "error", "-y",
		"-f", "lavfi", "-i", "color=c=red:s=8x8:d=0.1",
		"-filter_complex", fragment,
		"-map", "[vout]", "-frames:v", "1",
		"-f", "null", "-",
	)
}

// brightCentroid returns the mean (x, y) of pixels brighter than a mid
// threshold, and whether any such pixel was found.
func brightCentroid(f *clip.Frame) (x, y float64, ok bool) {
	var sx, sy, n float64
	for py := 0; py < f.H; py++ {
		row := f.Pix[py*f.Stride:]
		for px := 0; px < f.W; px++ {
			if row[px*3] > 128 {
				sx += float64(px)
				sy += float64(py)
				n++
			}
		}
	}
	if n == 0 {
		return 0, 0, false
	}
	return sx / n, sy / n, true
}

// TestRotateAngleDirectionParity runs the fragment RotateAngle emits through
// ffmpeg on an asymmetric frame and checks the bright marker lands in the same
// quadrant as imagex.RotateAngleInto (clockwise-positive), the correctness
// oracle for the Go path. A negated angle mirrored it into the wrong quadrant.
func TestRotateAngleDirectionParity(t *testing.T) {
	if !genmedia.Available() {
		t.Skip("ffmpeg/ffprobe not available")
	}
	const w, h = 100, 100
	src := clip.NewFrame(w, h, clip.RGB24)
	for py := 10; py < 30; py++ {
		for px := 20; px < 40; px++ {
			i := py*src.Stride + px*3
			src.Pix[i], src.Pix[i+1], src.Pix[i+2] = 255, 255, 255
		}
	}
	angle := math.Pi / 4 // 45 degrees clockwise

	goDst := clip.NewFrame(w, h, clip.RGB24)
	if err := imagex.RotateAngleInto(goDst, src, angle, [3]byte{}); err != nil {
		t.Fatalf("Go rotate: %v", err)
	}
	gx, gy, ok := brightCentroid(goDst)
	if !ok {
		t.Fatal("Go output has no bright pixels")
	}

	fragment := ffmpeg.RotateAngle("0:v", "vout", angle, w, h, [3]byte{})
	out := runFFmpeg(t, src.Pix,
		"-nostdin", "-loglevel", "error",
		"-f", "rawvideo", "-s", "100x100", "-pix_fmt", "rgb24", "-r", "1", "-i", "-",
		"-filter_complex", fragment,
		"-map", "[vout]", "-frames:v", "1",
		"-f", "rawvideo", "-pix_fmt", "rgb24", "-",
	)
	if len(out) != w*h*3 {
		t.Fatalf("ffmpeg output = %d bytes, want %d", len(out), w*h*3)
	}
	ffDst := clip.NewFrame(w, h, clip.RGB24)
	copy(ffDst.Pix, out)
	fx, fy, ok := brightCentroid(ffDst)
	if !ok {
		t.Fatal("ffmpeg output has no bright pixels")
	}

	// Both must land in the top-right quadrant: the marker starts top-left, so
	// a clockwise 45-degree turn carries it there. A counter-clockwise turn puts
	// it in the bottom-left instead.
	cx, cy := float64(w-1)/2, float64(h-1)/2
	if !(fx > cx && fy < cy) {
		t.Errorf("ffmpeg centroid = (%.1f, %.1f), want top-right quadrant (clockwise)", fx, fy)
	}
	if goQuad, ffQuad := quadrant(gx, gy, cx, cy), quadrant(fx, fy, cx, cy); goQuad != ffQuad {
		t.Errorf("quadrant mismatch: Go (%s) vs ffmpeg (%s)", goQuad, ffQuad)
	}
	if d := math.Hypot(fx-gx, fy-gy); d > 2 {
		t.Errorf("centroid distance = %.2f px (ffmpeg %.1f,%.1f vs Go %.1f,%.1f), want < 2", d, fx, fy, gx, gy)
	}
}

// quadrant names the half-plane of (x, y) relative to (cx, cy).
func quadrant(x, y, cx, cy float64) string {
	ns := "top"
	if y > cy {
		ns = "bottom"
	}
	ew := "left"
	if x > cx {
		ew = "right"
	}
	return ns + "-" + ew
}

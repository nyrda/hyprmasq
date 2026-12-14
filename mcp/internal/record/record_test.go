package record

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Video can reuse its buffers across captures, including padded rows and transparent
// edges, without changing a saved slide or leaving pixels from the previous window.
func TestVideoCanvas(t *testing.T) {
	c, err := newCanvas(64, 32)
	if err != nil {
		t.Fatal(err)
	}
	first := &Frame{Image: image.NewNRGBA(image.Rect(0, 0, 64, 32))}
	draw.Draw(first.Image, first.Image.Rect, image.White, image.Point{}, draw.Src)
	slide := c.compose(first, overlay{})
	scratch := c.videoFrame(first, overlay{caption: "one"})

	src := image.NewNRGBA(image.Rect(0, 0, 80, 40)).SubImage(image.Rect(7, 3, 66, 34)).(*image.NRGBA)
	draw.Draw(src, src.Rect, image.NewUniform(color.NRGBA{10, 70, 255, 255}), image.Point{}, draw.Src)
	src.SetNRGBA(10, 4, color.NRGBA{250, 50, 20, 100})
	src.SetNRGBA(11, 33, color.NRGBA{})
	got := c.videoFrame(&Frame{Image: src}, overlay{})
	want := image.NewRGBA(got.Rect)
	draw.Draw(want, want.Rect, image.NewUniform(backdrop), image.Point{}, draw.Src)
	draw.Draw(want, image.Rect(0, 32, c.width, c.height), image.NewUniform(barColor), image.Point{}, draw.Src)
	draw.Draw(want, image.Rect(3, 1, 62, 32), src, src.Rect.Min, draw.Over)
	if got != scratch || !bytes.Equal(got.Pix, want.Pix) {
		t.Fatal("the reused video frame differs from drawing onto a fresh backdrop")
	}
	if slide.RGBAAt(10, 10) != (color.RGBA{255, 255, 255, 255}) {
		t.Fatal("drawing video changed a slide")
	}
	// A full-size capture can still have transparent rows. Neither the old
	// overlay nor the previous picture may show through.
	full := &Frame{Image: image.NewNRGBA(first.Image.Rect)}
	draw.Draw(full.Image, image.Rect(0, 1, 64, 32), image.White, image.Point{}, draw.Src)
	plain := c.videoFrame(full, overlay{})
	if plain.RGBAAt(12, 0) != backdrop || plain.RGBAAt(12, 1) != (color.RGBA{255, 255, 255, 255}) ||
		!bytes.Equal(plain.Pix, c.compose(full, overlay{}).Pix) {
		t.Fatal("the passive frame retained pixels from an earlier frame")
	}
}

// fakeFFmpeg writes a script that stands in for ffmpeg, and returns options that run it.
func fakeFFmpeg(t *testing.T, script string) Options {
	t.Helper()
	path := filepath.Join(t.TempDir(), "ffmpeg")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+script+"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	return Options{Dir: t.TempDir(), GIFWidth: 800, FPS: 10, MaxSteps: 500, MaxTime: time.Minute, FFmpeg: path}
}

// A frame larger than a pipe's buffer, so that writing it waits for ffmpeg to read.
func bigFrame() *Frame {
	return &Frame{Image: image.NewNRGBA(image.Rect(0, 0, 640, 400)), Region: Rect{Width: 640, Height: 400}, Scale: 1, At: time.Now()}
}

// finishWithin fails the test when Finish does not return in time.
func finishWithin(t *testing.T, r *Recording, d time.Duration) error {
	t.Helper()
	done := make(chan error, 1)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), d)
		defer cancel()
		_, err := r.Finish(ctx)
		done <- err
	}()
	select {
	case err := <-done:
		return err
	case <-time.After(d + 5*time.Second):
		t.Fatal("Finish did not return")
		return nil
	}
}

// An ffmpeg that exits while frames are written, as on a full disk, stops the recording with its message, and
// finishing it returns.
func TestEncoderThatExits(t *testing.T) {
	opts := fakeFFmpeg(t, "head -c 100 > /dev/null\necho 'No space left on device' >&2\nexit 1")
	r, err := Start(Slides, opts, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	st, err := r.Begin("0xa1", bigFrame(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.End(bigFrame(), time.Now(), 0); err == nil || !strings.Contains(err.Error(), "No space left on device") {
		t.Errorf("End: %v", err)
	}
	if err := finishWithin(t, r, 2*time.Second); err == nil || !strings.Contains(err.Error(), "No space left on device") {
		t.Errorf("Finish: %v", err)
	}
}

// An ffmpeg that stops reading frames is stopped after writeTimeout, so that a stop or the session's end does not wait
// for it.
func TestEncoderThatHangs(t *testing.T) {
	if testing.Short() {
		t.Skip("waits for the write timeout; runs without -short")
	}
	r, err := Start(Slides, fakeFFmpeg(t, "exec sleep 60"), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	st, err := r.Begin("0xa1", bigFrame(), nil)
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	if err := st.End(bigFrame(), time.Now(), 0); err == nil || !strings.Contains(err.Error(), "ffmpeg read no frame for 5s") {
		t.Errorf("End: %v", err)
	}
	if took := time.Since(start); took > writeTimeout+2*time.Second {
		t.Errorf("End took %v", took)
	}
	finishWithin(t, r, 2*time.Second)
}

// Finish can expire while a sample still holds the recording lock. Its
// timeout also has to interrupt that sample, before the final hold.
func TestFinishInterruptsSample(t *testing.T) {
	opts := fakeFFmpeg(t, `head -c 1 >/dev/null
touch "$0.ready"
exec sleep 60`)
	r, err := Start(Video, opts, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	defer r.Abort()
	before := bigFrame()
	st, err := r.Begin("0xa1", before, nil)
	if err != nil {
		t.Fatal(err)
	}
	next := bigFrame()
	next.At = before.At.Add(time.Second)
	done := make(chan bool, 1)
	go func() { done <- st.Sample(next) }()
	for start := time.Now(); !exists(opts.FFmpeg + ".ready"); {
		if time.Since(start) > 3*time.Second {
			t.Fatal("the encoder never started reading")
		}
		time.Sleep(5 * time.Millisecond)
	}
	start := time.Now()
	err = finishWithin(t, r, 100*time.Millisecond)
	if err == nil || !strings.Contains(err.Error(), "deadline exceeded") || <-done {
		t.Fatalf("the sample was not interrupted: %v", err)
	}
	if took := time.Since(start); took > 2*time.Second {
		t.Fatalf("Finish waited %v for the sample", took)
	}
}

// Force the timeout callback to run after the last sample, before End
// returns. A refused step after the first has no more frames to write.
func TestVideoTimeoutBetweenWrites(t *testing.T) {
	r, err := Start(Video, fakeFFmpeg(t, "exec cat >/dev/null"), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	defer r.Abort()
	writeStep := func() {
		t.Helper()
		st, err := r.Begin("0xa1", bigFrame(), nil)
		if err != nil {
			t.Fatal(err)
		}
		if err := st.End(nil, time.Now(), 0); err != nil {
			t.Fatal(err)
		}
	}
	writeStep()
	st, err := r.Begin("0xa1", bigFrame(), []Mark{{Kind: "keys"}})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	stop := st.BoundWrites(ctx)
	cancel()
	<-st.writes.Done()
	if err := st.End(nil, time.Now(), 0); err != nil || stop() {
		t.Fatalf("the timeout should have fired without interrupting a write, got %v", err)
	}
	writeStep()
}

// Unlike a refused step, this one still owes a result frame when its
// budget expires. Report the missed write even if the pipe is writable.
func TestVideoTimeoutBeforeResult(t *testing.T) {
	r, err := Start(Video, fakeFFmpeg(t, "exec cat >/dev/null"), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	defer r.Abort()
	st, err := r.Begin("0xa1", bigFrame(), nil)
	if err != nil {
		t.Fatal(err)
	}
	expired, cancel := context.WithTimeout(t.Context(), 0)
	defer cancel()
	defer st.BoundWrites(expired)()
	<-st.writes.Done()
	if err := st.End(nil, time.Now(), 0); !errors.Is(err, context.DeadlineExceeded) || r.Err() != err {
		t.Fatalf("want a failed recording after a missed write, got %v", err)
	}
}

// Cancel after the bytes reach the real pipe, but before Write returns.
// Wait for the cancellation callback to set the expired deadline.
type cancelAfterWrite struct {
	framePipe
	cancel  context.CancelFunc
	expired chan struct{}
}

func (p *cancelAfterWrite) Write(b []byte) (int, error) {
	n, err := p.framePipe.Write(b)
	p.cancel()
	select {
	case <-p.expired:
	case <-time.After(3 * time.Second):
		return n, os.ErrDeadlineExceeded
	}
	return n, err
}

func (p *cancelAfterWrite) SetWriteDeadline(at time.Time) error {
	err := p.framePipe.SetWriteDeadline(at)
	if !at.After(time.Now()) {
		close(p.expired)
	}
	return err
}

func TestEncoderReusesPipeAfterLateCancellation(t *testing.T) {
	opts := fakeFFmpeg(t, `exec cat > "$0.frames"`)
	enc, err := startEncoder(opts.FFmpeg, filepath.Join(opts.Dir, "video"), 2, 2, 10, Video)
	if err != nil {
		t.Fatal(err)
	}
	defer enc.kill()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	pipe := enc.stdin
	enc.stdin = &cancelAfterWrite{pipe, cancel, make(chan struct{})}
	first, second := bytes.Repeat([]byte{1}, 16), bytes.Repeat([]byte{2}, 16)
	if err := enc.write(ctx, first); err != nil {
		t.Fatalf("the completed frame failed: %v", err)
	}
	enc.stdin = pipe
	if err := enc.write(t.Context(), second); err != nil {
		t.Fatalf("the previous step interrupted the next one: %v", err)
	}
	if err := enc.close(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(opts.FFmpeg + ".frames"); err != nil || !bytes.Equal(got, append(first, second...)) {
		t.Fatalf("want two complete frames, got %v, %v", got, err)
	}
}

// A successful wrapper can exit with its stderr still open in a child.
func TestEncoderInheritedStderr(t *testing.T) {
	opts := fakeFFmpeg(t, "cat >/dev/null\nsleep 3 &")
	enc, err := startEncoder(opts.FFmpeg, filepath.Join(opts.Dir, "video"), 320, 200, 10, Video)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if err := enc.close(ctx); err != nil {
		t.Fatal(err)
	}
}

func TestRunInheritedStderr(t *testing.T) {
	ffmpeg := fakeFFmpeg(t, "sleep 3 &").FFmpeg
	if err := run(t.Context(), ffmpeg, "-version"); err != nil {
		t.Fatal(err)
	}
}

// Recordings that start in the same second get names of their own, also in two sessions.
func TestStartReservesNames(t *testing.T) {
	opts := fakeFFmpeg(t, "exit 0")
	now := time.Now()
	a, err := Start(Slides, opts, now)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Abort()
	b, err := Start(Slides, opts, now)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Abort()
	stamp := now.Format("20060102-150405")
	if a.Path() != filepath.Join(opts.Dir, stamp+".mp4") || b.Path() != filepath.Join(opts.Dir, stamp+"-2.mp4") {
		t.Errorf("the recordings are %s and %s", a.Path(), b.Path())
	}
}

// CheckFFmpeg passes an ffmpeg that lists the libx264 encoder, which the videos are written with, and says why it
// fails one without it, one that cannot list its encoders, and one that does not exist.
func TestCheckFFmpeg(t *testing.T) {
	for _, c := range []struct {
		name, script string
		want         string // in the error, or "" for none
	}{
		{name: "libx264", script: `[ "$*" = "-hide_banner -nostdin -encoders" ] || exit 1
echo 'Encoders:'
echo ' V....D libx264              libx264 H.264 / AVC / MPEG-4 AVC / MPEG-4 part 10 (codec h264)'`},
		{name: "inherited output", script: "echo ' V....D libx264 H.264'\nsleep 3 &"},
		{name: "inherited output without libx264", script: "echo ' V....D libx264rgb H.264 RGB'\nsleep 3 &",
			want: "does not have"},
		// libx264rgb is another encoder, which the videos do not use.
		{name: "without libx264", script: "echo ' V....D libx264rgb           libx264 H.264 RGB'\necho ' V....D libopenh264          OpenH264 H.264'",
			want: "recording needs ffmpeg with the libx264 encoder, which FFMPEG does not have"},
		{name: "failing", script: "echo 'Unrecognized option' >&2\nexit 1", want: "FFMPEG cannot list its encoders: Unrecognized option"},
	} {
		t.Run(c.name, func(t *testing.T) {
			ffmpeg := fakeFFmpeg(t, c.script).FFmpeg
			path, err := CheckFFmpeg(context.Background(), ffmpeg)
			want := strings.ReplaceAll(c.want, "FFMPEG", ffmpeg)
			if path != ffmpeg || (want == "") != (err == nil) || (err != nil && !strings.Contains(err.Error(), want)) {
				t.Errorf("%q, %v; want %q", path, err, want)
			}
		})
	}
	if _, err := CheckFFmpeg(context.Background(), "/nonexistent/ffmpeg"); err == nil || !strings.HasPrefix(err.Error(), `recording needs ffmpeg, and "/nonexistent/ffmpeg" cannot be run: `) {
		t.Errorf("a missing ffmpeg: %v", err)
	}
}

// A wrapper whose child keeps ffmpeg's output open does not hold CheckFFmpeg past its time.
func TestCheckFFmpegTimesOut(t *testing.T) {
	ffmpeg := fakeFFmpeg(t, "sleep 30 &\nsleep 30").FFmpeg
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	start := time.Now()
	if _, err := CheckFFmpeg(ctx, ffmpeg); err == nil || !strings.Contains(err.Error(), "did not list its encoders in time") {
		t.Errorf("%v", err)
	}
	if took := time.Since(start); took > 10*time.Second {
		t.Errorf("took %v", took)
	}
}

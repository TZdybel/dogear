package picture

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"io"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/gen2brain/h265/heic"
)

// HEIC, the format of iPhone photos, is a film format inside. A file of a few
// kilobytes can hold thousands of large pictures, and the decoder unpacks them
// all. So a second, short-lived Dogear reads these files, with limits for memory
// and time, and only the small picture comes back from it.

// ReaderCommand is the argument with which Dogear only reads a HEIC picture:
// see RunReader.
const ReaderCommand = "read-heic"

const (
	// heicMemory is what reading a picture may take. One of 24 megapixels, as
	// iPhones take them, needs about 250 MB.
	heicMemory = 600 << 20
	// heicTime is long enough for a Raspberry Pi.
	heicTime = time.Minute

	nobody = 65534 // the user "nobody" in the image, as for yt-dlp
)

// What the reader's exit code says.
const (
	exitFailed   = 1
	exitFormat   = 3
	exitTooLarge = 4
)

// isHEIC looks for the names of the format at the start of a file. AVIF files
// begin the same way, with other names.
func isHEIC(data []byte) bool {
	if len(data) < 16 || string(data[4:8]) != "ftyp" {
		return false
	}
	end := min(int64(binary.BigEndian.Uint32(data)), int64(len(data)), 4096)
	for at := int64(8); at+4 <= end; at += 4 {
		// The four bytes after the first name are a version.
		if at != 12 && slices.Contains([]string{"heic", "heix", "heim", "heis", "hevc", "hevx"}, string(data[at:at+4])) {
			return true
		}
	}
	return false
}

// readHEIC has a second Dogear read the picture. It comes back upright, and its
// longest side is at most side.
func readHEIC(data []byte, side int) (*image.RGBA, error) {
	program, err := os.Executable()
	if err != nil {
		return nil, fmt.Errorf("reading a HEIC picture: %w", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), heicTime)
	defer cancel()
	var out, said bytes.Buffer
	cmd := exec.CommandContext(ctx, program, ReaderCommand, strconv.Itoa(side)) //nolint:gosec // this program, with a number of our own
	cmd.Env = []string{}                                                        // ours holds secrets
	cmd.Dir = "/"
	cmd.Stdin, cmd.Stdout, cmd.Stderr = bytes.NewReader(data), &out, &said
	cmd.WaitDelay = 5 * time.Second
	if os.Geteuid() == 0 { // in the image
		cmd.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: nobody, Gid: nobody}}
	}
	err = cmd.Run()
	if cmd.ProcessState == nil { // it did not even start
		return nil, fmt.Errorf("reading a HEIC picture: %w", err)
	}
	switch code := cmd.ProcessState.ExitCode(); {
	case ctx.Err() != nil:
		return nil, fmt.Errorf("%w: reading it took too long", ErrTooLarge)
	case code == exitTooLarge:
		return nil, ErrTooLarge
	case err != nil:
		// Also when it ran out of memory: a picture within the limits doesn't.
		line, _, _ := strings.Cut(said.String(), "\n")
		return nil, fmt.Errorf("%w: %w: %s", ErrFormat, err, line)
	}
	return unpack(out.Bytes(), side)
}

// RunReader is all that Dogear does when its first argument is ReaderCommand: it
// reads a HEIC picture from in and writes it to out as plain pixels, shrunk to
// the longest side that the second argument names. It returns the exit code.
func RunReader(args []string, in io.Reader, out, said io.Writer) int {
	side := 0
	if len(args) == 1 {
		side, _ = strconv.Atoi(args[0])
	}
	if side < 1 {
		_, _ = fmt.Fprintln(said, "Dogear uses this command itself, to read HEIC pictures.")
		return exitFailed
	}
	img, err := decodeHEIC(in, side)
	if err == nil {
		_, err = out.Write(pack(img))
	}
	switch {
	case err == nil:
		return 0
	case errors.Is(err, ErrTooLarge):
		return exitTooLarge
	}
	_, _ = fmt.Fprintln(said, err)
	if errors.Is(err, ErrFormat) {
		return exitFormat
	}
	return exitFailed
}

// LimitMemory keeps the whole program to what a HEIC picture may take. Only Linux
// can do it, which the image is. macOS, for development, refuses such a limit.
func LimitMemory() error {
	if runtime.GOOS != "linux" {
		return nil
	}
	return syscall.Setrlimit(syscall.RLIMIT_DATA, &syscall.Rlimit{Cur: heicMemory, Max: heicMemory})
}

func decodeHEIC(in io.Reader, side int) (*image.RGBA, error) {
	data, err := io.ReadAll(in)
	if err != nil {
		return nil, err
	}
	c, err := heic.DecodeConfig(bytes.NewReader(data))
	if err != nil || c.Width < 1 || c.Height < 1 {
		return nil, fmt.Errorf("%w: %v", ErrFormat, err) //nolint:errorlint // only for the log
	}
	most := MaxPixels / 2 // twice the memory of a JPEG
	if c.ColorModel == color.NRGBA64Model {
		most /= 2
	}
	if max(c.Width, c.Height) > maxSide || int64(c.Width)*int64(c.Height) > int64(most) {
		return nil, ErrTooLarge
	}
	// The decoder turns the picture by what the file says. Its EXIF data
	// repeats that, so turning it by both would be wrong.
	img, err := heic.Decode(bytes.NewReader(data), heic.Options{AutoRotate: true, FrameSizeLimit: most, Threads: 1})
	if err != nil || img.Bounds().Empty() {
		return nil, fmt.Errorf("%w: %v", ErrFormat, err) //nolint:errorlint // only for the log
	}
	size := img.Bounds().Size()
	return shrink(img, float64(side)/float64(max(size.X, size.Y))), nil
}

// pack writes a picture as its width, its height and its pixels.
func pack(img *image.RGBA) []byte {
	size := img.Bounds().Size()
	out := binary.BigEndian.AppendUint32(nil, uint32(size.X)) //nolint:gosec // at most maxSide
	out = binary.BigEndian.AppendUint32(out, uint32(size.Y))  //nolint:gosec // at most maxSide
	return append(out, img.Pix...)
}

// unpack reads what pack wrote. It trusts nothing: the other process has read a
// file from outside.
func unpack(data []byte, side int) (*image.RGBA, error) {
	if len(data) < 8 {
		return nil, fmt.Errorf("%w: no picture came back", ErrFormat)
	}
	w, h := int64(binary.BigEndian.Uint32(data)), int64(binary.BigEndian.Uint32(data[4:]))
	pix := data[8:]
	if w < 1 || h < 1 || max(w, h) > int64(side) || int64(len(pix)) != 4*w*h {
		return nil, fmt.Errorf("%w: what came back is not a picture", ErrFormat)
	}
	return &image.RGBA{Pix: pix, Stride: int(4 * w), Rect: image.Rect(0, 0, int(w), int(h))}, nil
}

package warm

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"syscall"
	"time"

	"github.com/yuribodo/vox/internal/asr"
	"github.com/yuribodo/vox/internal/toggle"
)

// Live partial transcripts. While a recording runs, the supervisor sends the
// last partialWindow of the growing WAV to its whisper-server and publishes
// the text as desktop-partial.json for the overlay. The pasted transcript
// never comes from it. whisper-server decodes one request at a time, so a
// partial in flight when the take ends delays the final transcription by at
// most one partial pass; the window bounds that pass (see docs/architecture.md).
const (
	partialWindow  = 15 * time.Second
	partialMinimum = 500 * time.Millisecond
	partialTimeout = 5 * time.Second
)

// partialEvery is how often a partial pass starts; tests shorten it.
var partialEvery = 800 * time.Millisecond

func partialPath(dir string) string { return filepath.Join(dir, "desktop-partial.json") }

// Partial is desktop-partial.json. StartedAt is the take's recording.json
// started_at, so a reader can ignore text left from an earlier take.
type Partial struct {
	StartedAt time.Time `json:"started_at"`
	Text      string    `json:"text"`
}

// publishPartials runs until ctx ends. One pass runs at a time: ticks that
// fall during a pass are dropped, so requests never queue up behind each other.
func publishPartials(ctx context.Context, dir, url string, every time.Duration, active func(string) (toggle.State, bool)) {
	defer os.Remove(partialPath(dir))
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	var published time.Time // StartedAt of the take on file; zero when none
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		state, ok := active(dir)
		if !published.IsZero() && (!ok || !state.StartedAt.Equal(published)) {
			_ = os.Remove(partialPath(dir))
			published = time.Time{}
		}
		if !ok {
			continue
		}
		text, err := transcribeTail(ctx, url, state.AudioPath)
		if err != nil || text == "" {
			continue
		}
		// The take may have ended while whisper-server worked.
		if now, ok := active(dir); !ok || !now.StartedAt.Equal(state.StartedAt) {
			continue
		}
		if writePrivate(partialPath(dir), Partial{StartedAt: state.StartedAt, Text: text}) == nil {
			published = state.StartedAt
		}
	}
}

// transcribeTail sends the end of the recording to whisper-server with its
// default greedy decoding, which is cheaper than the final beam search.
// temperature_inc=0 turns off the temperature fallback, so a pass is one
// decode even on noisy audio.
func transcribeTail(ctx context.Context, url, audioPath string) (string, error) {
	wav, err := tailWAV(audioPath, partialWindow)
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(ctx, partialTimeout)
	defer cancel()
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	part, err := form.CreateFormFile("file", "partial.wav")
	if err != nil {
		return "", err
	}
	_, _ = part.Write(wav)
	_ = form.WriteField("response_format", "json")
	_ = form.WriteField("no_timestamps", "true")
	_ = form.WriteField("temperature_inc", "0")
	if err := form.Close(); err != nil {
		return "", err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, url+"/inference", &body)
	if err != nil {
		return "", err
	}
	request.Header.Set("Content-Type", form.FormDataContentType())
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return "", err // never logged: the URL holds the token
	}
	defer response.Body.Close()
	var parsed struct {
		Text string `json:"text"`
	}
	if response.StatusCode != http.StatusOK {
		return "", fmt.Errorf("whisper-server: status %d", response.StatusCode)
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&parsed); err != nil {
		return "", err
	}
	return asr.SingleLine(parsed.Text), nil
}

// tailWAV returns the last window of a mono 16-bit PCM WAV that pw-record is
// still writing, as a complete WAV. The header sizes are not final yet, so
// the data chunk is taken to run to the end of the file.
func tailWAV(path string, window time.Duration) ([]byte, error) {
	file, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return nil, errors.New("recording is not a regular file")
	}
	header := make([]byte, 4096)
	n, err := io.ReadFull(file, header)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) {
		return nil, err
	}
	header = header[:n]
	if n < 12 || string(header[0:4]) != "RIFF" || string(header[8:12]) != "WAVE" {
		return nil, errors.New("recording is not a RIFF/WAVE file yet")
	}
	var rate int64
	for offset := 12; offset+8 <= len(header); {
		id, size := string(header[offset:offset+4]), int(binary.LittleEndian.Uint32(header[offset+4:]))
		start := offset + 8
		switch id {
		case "fmt ":
			if start+16 > len(header) {
				return nil, errors.New("truncated WAV format")
			}
			format := header[start : start+16]
			if binary.LittleEndian.Uint16(format[0:]) != 1 || binary.LittleEndian.Uint16(format[2:]) != 1 || binary.LittleEndian.Uint16(format[14:]) != 16 {
				return nil, errors.New("recording is not mono 16-bit PCM")
			}
			rate = int64(binary.LittleEndian.Uint32(format[4:]))
		case "data":
			if rate == 0 {
				return nil, errors.New("WAV data before its format")
			}
			samples := (info.Size() - int64(start)) / 2
			keep := min(samples, int64(window.Seconds()*float64(rate)))
			if keep < int64(partialMinimum.Seconds()*float64(rate)) {
				return nil, errors.New("recording is too short for a partial")
			}
			out := wavHeader(uint32(rate), uint32(keep*2))
			pcm := out[44:]
			if _, err := file.ReadAt(pcm, int64(start)+(samples-keep)*2); err != nil {
				return nil, err
			}
			return out, nil
		}
		offset = start + size + size%2
	}
	return nil, errors.New("recording has no audio yet")
}

// wavHeader returns a mono 16-bit PCM WAV header followed by dataBytes of
// zeroed room for the samples.
func wavHeader(rate, dataBytes uint32) []byte {
	out := make([]byte, 44+int(dataBytes))
	copy(out[0:], "RIFF")
	binary.LittleEndian.PutUint32(out[4:], 36+dataBytes)
	copy(out[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(out[16:], 16)
	binary.LittleEndian.PutUint16(out[20:], 1)
	binary.LittleEndian.PutUint16(out[22:], 1)
	binary.LittleEndian.PutUint32(out[24:], rate)
	binary.LittleEndian.PutUint32(out[28:], rate*2)
	binary.LittleEndian.PutUint16(out[32:], 2)
	binary.LittleEndian.PutUint16(out[34:], 16)
	copy(out[36:], "data")
	binary.LittleEndian.PutUint32(out[40:], dataBytes)
	return out
}

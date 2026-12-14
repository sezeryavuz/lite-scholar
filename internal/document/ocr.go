package document

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"
)

type Word struct {
	Text       string    `json:"text,omitempty"`
	Box        [4]uint32 `json:"box,omitempty"`
	Confidence uint32    `json:"confidence"`
}
type Transcription struct {
	Page        int    `json:"page,omitempty"`
	Engine      string `json:"engine,omitempty"`
	Model       string `json:"model_sha256"`
	Language    string `json:"language,omitempty"`
	DPI         int    `json:"dpi,omitempty"`
	Orientation int    `json:"orientation"`
	Crop        [4]int `json:"crop,omitempty"`
	Words       []Word `json:"words,omitempty"`
	Quality     string `json:"quality,omitempty"`
	Source      string `json:"source_sha256,omitempty"`
	Review      string `json:"review,omitempty"`
}

func OCR(parent context.Context, language string, n, w, h int, gray []byte) (Transcription, error) {
	v := Transcription{Page: n, Engine: "Tesseract 5.5.5", Language: language, DPI: 300, Crop: [4]int{0, 0, w, h}, Review: "visual review required", Quality: "suspect · check signs, units and columns"}
	expected := map[string]string{"eng": "7d4322bd2a7749724879683fc3912cb542f19906c83bcc1a52132556427170b2", "tur": "7393381111e1152420fc4092cb44eef4237580d21b92bf30d7d221aad192c6b7"}[language]
	if expected == "" || n < 1 || n > 200 || w < 1 || h < 1 || w > 4096 || h > 4096 || len(gray) != w*h {
		return v, invalid
	}
	select {
	case active <- struct{}{}:
		defer func() { <-active }()
	default:
		return v, invalid
	}
	exe, _ := os.Executable()
	dir := filepath.Dir(exe)
	data := filepath.Join(dir, "tessdata")
	for _, file := range []string{filepath.Join(dir, "lite-ocr"), filepath.Join(data, language+".traineddata")} {
		info, err := os.Lstat(file)
		if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0022 != 0 {
			return v, invalid
		}
	}
	if rss := resident(os.Getpid()); rss == 0 || rss > 448*MiB {
		return v, invalid
	}
	f, e := os.Open(filepath.Join(data, language+".traineddata"))
	if e != nil {
		return v, invalid
	}
	model, e := io.ReadAll(io.LimitReader(f, 8*MiB))
	f.Close()
	if e != nil || fmt.Sprintf("%x", sha256.Sum256(model)) != expected {
		return v, invalid
	}
	v.Model = expected
	v.Source = fmt.Sprintf("%x", sha256.Sum256(gray))
	ctx, cancel := context.WithTimeout(parent, 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, filepath.Join(dir, "lite-ocr"), language, "page")
	cmd.Dir = "/"
	cmd.Env = []string{"LANG=C", "OMP_THREAD_LIMIT=1"}
	header := make([]byte, 8)
	binary.LittleEndian.PutUint32(header, uint32(w))
	binary.LittleEndian.PutUint32(header[4:], uint32(h))
	// Send only the bytes checked above. The helper never reopens a model path.
	cmd.Stdin = io.MultiReader(bytes.NewReader(model), bytes.NewReader(header), bytes.NewReader(gray))
	out, e := cmd.StdoutPipe()
	if e != nil {
		return v, invalid
	}
	if e = cmd.Start(); e != nil {
		return v, invalid
	}
	go func(pid int) {
		tick := time.NewTicker(10 * time.Millisecond)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
				if resident(pid) > 1024*MiB {
					cancel()
					return
				}
			}
		}
	}(cmd.Process.Pid)
	b, err := io.ReadAll(io.LimitReader(out, 2*MiB+1))
	if err != nil || len(b) > 2*MiB {
		cancel()
	}
	if cmd.Wait() != nil || err != nil || len(b) > 2*MiB || !bytes.HasPrefix(b, []byte("LSO2")) {
		return v, invalid
	}
	b = b[4:]
	for len(b) >= 4 {
		size := int(binary.LittleEndian.Uint32(b))
		b = b[4:]
		if size == 0 && len(b) == 0 {
			return v, nil
		}
		if size == 0 || size > 4096 || len(b) < size+20 || len(v.Words) >= 20000 {
			return v, invalid
		}
		word := Word{Text: string(b[:size])}
		b = b[size:]
		if !utf8.ValidString(word.Text) || strings.IndexFunc(word.Text, func(r rune) bool {
			return r < 32 || r == 127 || r >= 0x202a && r <= 0x202e || r >= 0x2066 && r <= 0x2069
		}) >= 0 {
			return v, invalid
		}
		for i := range word.Box {
			word.Box[i] = binary.LittleEndian.Uint32(b)
			b = b[4:]
		}
		word.Confidence = binary.LittleEndian.Uint32(b)
		b = b[4:]
		box := word.Box
		if box[0] >= box[2] || box[1] >= box[3] || int(box[2]) > w || int(box[3]) > h || word.Confidence > 100 {
			return v, invalid
		}
		v.Words = append(v.Words, word)
	}
	return v, invalid
}

package preview

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"strings"
	"unicode/utf8"
)

const textLimit = 32 << 10

type Summary struct {
	Kind string   `json:"kind"`
	Text string   `json:"text,omitempty"`
	Rows []string `json:"rows,omitempty"`
}

func isText(data []byte) bool {
	typ := http.DetectContentType(data)
	return strings.HasPrefix(typ, "text/") && utf8.Valid(data) && !bytes.ContainsAny(data, "\x00\x1b")
}

func formatText(data []byte) string {
	var out bytes.Buffer
	// Bound indentation growth for deeply nested input.
	if len(data) <= textLimit && bytes.Count(data, []byte("{"))+bytes.Count(data, []byte("[")) <= 256 &&
		json.Indent(&out, data, "", "  ") == nil && out.Len() <= textLimit {
		return out.String()
	}
	return string(data)
}

// Keep the board snapshot independent of file contents. Read a summary only
// for a visible thumbnail or an explicit preview.
func Terminal(r io.ReadSeeker) (Summary, error) {
	browser := Summary{Kind: "browser"}
	cfg, _, err := image.DecodeConfig(r)
	if _, seekErr := r.Seek(0, io.SeekStart); seekErr != nil {
		return browser, seekErr
	}
	if err == nil {
		if cfg.Height < 1 || cfg.Width < 1 || cfg.Width > 16_000_000/cfg.Height {
			return browser, nil
		}
		img, _, err := image.Decode(r)
		if err != nil {
			return browser, nil
		}
		return Summary{Kind: "image", Rows: thumbnail(img)}, nil
	}
	data, err := io.ReadAll(io.LimitReader(r, textLimit+1))
	if err != nil {
		return browser, err
	}
	if len(data) > textLimit || !isText(data) {
		return browser, nil
	}
	return Summary{Kind: "text", Text: formatText(data)}, nil
}

// Each terminal cell represents two vertical RGB samples. Fit the image into
// 12 by 8 samples and average a small grid to preserve fine lines in screenshots.
func thumbnail(img image.Image) []string {
	b := img.Bounds()
	scale := min(12.0/float64(b.Dx()), 8.0/float64(b.Dy()))
	w := max(1, int(float64(b.Dx())*scale+0.5))
	h := max(2, 2*int(float64(b.Dy())*scale/2+0.5))
	rows := make([]string, h)
	for y := range h {
		var line strings.Builder
		for x := range w {
			var red, green, blue uint32
			for j := range 4 {
				sy := b.Min.Y + ((y*8+2*j+1)*b.Dy())/(h*8)
				for i := range 4 {
					sx := b.Min.X + ((x*8+2*i+1)*b.Dx())/(w*8)
					r, g, bl, a := img.At(sx, sy).RGBA()
					red += r + 65535 - a
					green += g + 65535 - a
					blue += bl + 65535 - a
				}
			}
			fmt.Fprintf(&line, "%02x%02x%02x", red>>12, green>>12, blue>>12)
		}
		rows[y] = line.String()
	}
	return rows
}

package main

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"

	"maunium.net/go/mautrix"
	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/id"
)

// Icons are generated at startup and uploaded once, so the bot needs no bundled assets.
type Icons struct {
	Square    *ButtonIcon // 64x64 image, with info
	Wide      *ButtonIcon // 96x48 non-square image, with dimensions in info (as the MSC asks)
	NoInfo    *ButtonIcon // square image without info (clients assume square)
	WithEmoji *ButtonIcon // image + emoji fallback
}

func drawCircle(w, h int, fg, bg color.RGBA) []byte {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	cx, cy := float64(w)/2, float64(h)/2
	r := min(cx, cy) * 0.9
	for y := range h {
		for x := range w {
			dx, dy := float64(x)+0.5-cx, float64(y)+0.5-cy
			if dx*dx+dy*dy <= r*r {
				img.SetRGBA(x, y, fg)
			} else {
				img.SetRGBA(x, y, bg)
			}
		}
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

func drawStripes(w, h int, a, b color.RGBA) []byte {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			if (x/8)%2 == 0 {
				img.SetRGBA(x, y, a)
			} else {
				img.SetRGBA(x, y, b)
			}
		}
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

func uploadIcon(ctx context.Context, cli *mautrix.Client, data []byte, name string) (id.ContentURIString, error) {
	resp, err := cli.UploadBytesWithName(ctx, data, "image/png", name)
	if err != nil {
		return "", err
	}
	return resp.ContentURI.CUString(), nil
}

func UploadIcons(ctx context.Context, cli *mautrix.Client) (*Icons, error) {
	transparent := color.RGBA{}
	blue := color.RGBA{R: 0x2b, G: 0x7c, B: 0xff, A: 0xff}
	orange := color.RGBA{R: 0xff, G: 0x8a, B: 0x00, A: 0xff}
	purple := color.RGBA{R: 0x8e, G: 0x44, B: 0xad, A: 0xff}

	square := drawCircle(64, 64, blue, transparent)
	wide := drawStripes(96, 48, orange, purple)
	plain := drawCircle(64, 64, purple, transparent)

	squareURL, err := uploadIcon(ctx, cli, square, "circle.png")
	if err != nil {
		return nil, err
	}
	wideURL, err := uploadIcon(ctx, cli, wide, "stripes.png")
	if err != nil {
		return nil, err
	}
	plainURL, err := uploadIcon(ctx, cli, plain, "plain.png")
	if err != nil {
		return nil, err
	}
	return &Icons{
		Square: &ButtonIcon{URL: squareURL, Info: &event.FileInfo{MimeType: "image/png", Width: 64, Height: 64, Size: len(square)}},
		Wide:   &ButtonIcon{URL: wideURL, Info: &event.FileInfo{MimeType: "image/png", Width: 96, Height: 48, Size: len(wide)}},
		NoInfo: &ButtonIcon{URL: plainURL},
		WithEmoji: &ButtonIcon{
			URL:   squareURL,
			Emoji: "🔵",
			Info:  &event.FileInfo{MimeType: "image/png", Width: 64, Height: 64, Size: len(square)},
		},
	}, nil
}

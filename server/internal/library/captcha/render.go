package captcha

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
	"math/rand/v2"

	"github.com/gogf/gf/v2/errors/gerror"
)

const (
	// ImageWidth、ImageHeight 是验证码图片的像素尺寸。
	ImageWidth  = 120
	ImageHeight = 40

	noiseDots          = 140
	backgroundLines    = 3
	foregroundLines    = 2
	maxGlyphAngle      = 0.45 // 约 ±26°
	minGlyphScale      = 3.2
	maxGlyphScale      = 3.9
	maxGlyphShiftY     = 3
	glyphCellPadding   = 6
	glyphCenterJitterX = 2
)

// render 把答案画成 PNG：浅色背景、噪点、干扰线，字符按随机比例放大、随机旋转和上下错位，最后再压两条干扰线。
// 画图用的随机数只影响外观，不参与答案生成。
func render(answer string) ([]byte, error) {
	img := image.NewNRGBA(image.Rect(0, 0, ImageWidth, ImageHeight))
	background := color.NRGBA{R: uint8(232 + rand.IntN(20)), G: uint8(232 + rand.IntN(20)), B: uint8(232 + rand.IntN(20)), A: 255}
	for y := range ImageHeight {
		for x := range ImageWidth {
			img.SetNRGBA(x, y, background)
		}
	}
	for range noiseDots {
		img.SetNRGBA(rand.IntN(ImageWidth), rand.IntN(ImageHeight), randomColor(90, 200))
	}
	for range backgroundLines {
		drawRandomLine(img, randomColor(110, 190))
	}
	if len(answer) > 0 {
		cell := float64(ImageWidth-2*glyphCellPadding) / float64(len(answer))
		for index := 0; index < len(answer); index++ {
			centerX := float64(glyphCellPadding) + cell*(float64(index)+0.5) + float64(rand.IntN(2*glyphCenterJitterX+1)-glyphCenterJitterX)
			centerY := float64(ImageHeight)/2 + float64(rand.IntN(2*maxGlyphShiftY+1)-maxGlyphShiftY)
			scale := minGlyphScale + rand.Float64()*(maxGlyphScale-minGlyphScale)
			angle := (rand.Float64()*2 - 1) * maxGlyphAngle
			drawGlyph(img, answer[index], centerX, centerY, scale, angle, randomColor(20, 110))
		}
	}
	for range foregroundLines {
		drawRandomLine(img, randomColor(40, 140))
	}
	var buffer bytes.Buffer
	if err := png.Encode(&buffer, img); err != nil {
		return nil, gerror.Wrap(err, "encode captcha image")
	}
	return buffer.Bytes(), nil
}

// drawGlyph 对字形所在区域的每个像素做逆旋转，落在笔画上的像素着色；比逐点放大后旋转更不容易留下空洞。
func drawGlyph(img *image.NRGBA, char byte, centerX, centerY, scale, angle float64, ink color.NRGBA) {
	cos, sin := math.Cos(angle), math.Sin(angle)
	radius := int(math.Ceil(scale * math.Hypot(glyphWidth, glyphHeight) / 2))
	for y := int(centerY) - radius; y <= int(centerY)+radius; y++ {
		for x := int(centerX) - radius; x <= int(centerX)+radius; x++ {
			if x < 0 || y < 0 || x >= ImageWidth || y >= ImageHeight {
				continue
			}
			dx, dy := float64(x)-centerX, float64(y)-centerY
			u := (dx*cos+dy*sin)/scale + glyphWidth/2.0
			v := (-dx*sin+dy*cos)/scale + glyphHeight/2.0
			if u < 0 || v < 0 {
				continue
			}
			if glyphPixel(char, int(u), int(v)) {
				img.SetNRGBA(x, y, ink)
			}
		}
	}
}

// drawRandomLine 从左边缘附近画到右边缘附近，线宽 1～2 像素。
func drawRandomLine(img *image.NRGBA, ink color.NRGBA) {
	x0, y0 := rand.IntN(ImageWidth/4), rand.IntN(ImageHeight)
	x1, y1 := ImageWidth-1-rand.IntN(ImageWidth/4), rand.IntN(ImageHeight)
	thick := 1 + rand.IntN(2)
	steps := max(abs(x1-x0), abs(y1-y0))
	for step := 0; step <= steps; step++ {
		t := float64(step) / float64(max(steps, 1))
		x := int(math.Round(float64(x0) + t*float64(x1-x0)))
		y := int(math.Round(float64(y0) + t*float64(y1-y0)))
		for offset := 0; offset < thick; offset++ {
			if y+offset >= 0 && y+offset < ImageHeight && x >= 0 && x < ImageWidth {
				img.SetNRGBA(x, y+offset, ink)
			}
		}
	}
}

func randomColor(low, high int) color.NRGBA {
	span := high - low + 1
	return color.NRGBA{R: uint8(low + rand.IntN(span)), G: uint8(low + rand.IntN(span)), B: uint8(low + rand.IntN(span)), A: 255}
}

func abs(value int) int {
	if value < 0 {
		return -value
	}
	return value
}

package image_hash

import (
	"image"
	"image/color"
	"image/draw"
	"testing"
)

func fixture(size int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	for y := range size {
		for x := range size {
			img.SetRGBA(x, y, color.RGBA{uint8(x*7 + y), uint8(x * y), uint8(y*13 - x), 255})
		}
	}
	return img
}

func TestBlurHash(t *testing.T) {
	v, err := EncodeBlurHashFast(fixture(64))
	if err != nil || v != "UfG[+*NHNI1gRji|Nbr@j1adjZoKi_e:bFfi" {
		t.Errorf("blur hash = %s, err = %v", v, err)
	}
}

func TestImageHash(t *testing.T) {
	h, err := NewPHash64(fixture(64))
	if err != nil || h.String() != "p:84091b1f3f3e38f8" {
		t.Errorf("64 = %s, err = %v", h, err)
	}
	big, err := NewPHash256(fixture(256))
	if err != nil || big.String() != "p:800002a82aab02aa2aaa02ae2aaa02ae3aea02ef7fbe02ae7fff03ff7fff02ef" {
		t.Errorf("256 = %s, err = %v", big, err)
	}
}

func TestImageSize(t *testing.T) {
	for _, img := range []image.Image{nil, fixture(32), image.NewRGBA(image.Rect(0, 0, 64, 32)), image.NewRGBA(image.Rect(0, 0, 256, 32))} {
		if _, err := NewPHash64(img); err == nil {
			t.Error("expected PHash64 size error")
		}
		if _, err := NewPHash256(img); err == nil {
			t.Error("expected PHash256 size error")
		}
		if _, err := EncodeBlurHashFast(img); err == nil {
			t.Error("expected BlurHash size error")
		}
	}
}

func BenchmarkPHash64(b *testing.B) {
	img := fixture(64)
	b.ReportAllocs()
	for b.Loop() {
		if _, err := NewPHash64(img); err != nil {
			b.Fatal(err)
		}
	}
}
func BenchmarkPHash256(b *testing.B) {
	img := fixture(256)
	b.ReportAllocs()
	for b.Loop() {
		if _, err := NewPHash256(img); err != nil {
			b.Fatal(err)
		}
	}
}
func BenchmarkBlurHash100(b *testing.B) {
	img := fixture(64)
	for b.Loop() {
		if _, err := EncodeBlurHashFast(img); err != nil {
			b.Fatal(err)
		}
	}
}

func TestSubimage(t *testing.T) {
	src := fixture(64)
	dst := image.NewRGBA(image.Rect(4, 6, 68, 70))
	draw.Draw(dst, dst.Bounds(), src, image.Point{}, draw.Src)
	h1, _ := NewPHash64(src)
	h2, err := NewPHash64(dst)
	if err != nil || h1 != h2 {
		t.Fatal("subimage hash differs")
	}
	b1, _ := EncodeBlurHashFast(src)
	b2, err := EncodeBlurHashFast(dst)
	if err != nil || b1 != b2 {
		t.Fatal("subimage blur hash differs")
	}
}

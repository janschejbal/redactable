package main

import (
	"image"
	"image/color"
	"testing"
)

func imageWithPixel(r, g, b, a uint8) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, 10, 20))
	img.Set(1, 2, color.NRGBA{r, g, b, a})
	return img
}

func TestValidate(t *testing.T) {
	for _, tc := range []struct {
		name string
		img  *image.NRGBA
	}{
		{"1x1 image", image.NewNRGBA(image.Rect(0, 0, 1, 1))},
		{"10x20 image", image.NewNRGBA(image.Rect(0, 0, 10, 20))},
		{"255x255 image", image.NewNRGBA(image.Rect(0, 0, 255, 255))},
		{"256x256 image", image.NewNRGBA(image.Rect(0, 0, 256, 256))},
		{"redacted pixel", imageWithPixel(0, 0, 0, 0)},
		{"white pixel", imageWithPixel(255, 255, 255, 255)},
		{"red pixel", imageWithPixel(255, 0, 0, 255)},
		{"green pixel", imageWithPixel(0, 255, 0, 255)},
		{"blue pixel", imageWithPixel(0, 0, 255, 255)},
		{"black pixel", imageWithPixel(0, 0, 0, 255)},
		{"dark grey pixel", imageWithPixel(1, 1, 1, 255)},
		{"dark red pixel", imageWithPixel(1, 0, 0, 255)},
		{"dark green pixel", imageWithPixel(0, 1, 0, 255)},
		{"dark blue pixel", imageWithPixel(0, 0, 1, 255)},
	} {
		if err := Validate(tc.img); err != nil {
			t.Errorf("Validate(%s): got error %q, want no error", tc.name, err)
		}
	}

	for _, tc := range []struct {
		name string
		img  *image.NRGBA
	}{
		{"nil", nil},
		{"no width", image.NewNRGBA(image.Rect(0, 0, 0, 10))},
		{"no height", image.NewNRGBA(image.Rect(0, 0, 10, 0))},
		{"no width/height", image.NewNRGBA(image.Rect(0, 0, 0, 0))},
		{"negative x start", image.NewNRGBA(image.Rect(-1, 0, 10, 10))},
		{"negative y start", image.NewNRGBA(image.Rect(0, -1, 10, 10))},
		{"negative x/y start", image.NewNRGBA(image.Rect(-1, -1, 10, 10))},
		{"x start > 0", image.NewNRGBA(image.Rect(1, 0, 10, 10))},
		{"y start > 0", image.NewNRGBA(image.Rect(0, 1, 10, 10))},
		{"x/y start > 0", image.NewNRGBA(image.Rect(1, 1, 10, 10))},
		{"too big x with real image", image.NewNRGBA(image.Rect(0, 0, 1, 65536))},
		{"too big y with real image", image.NewNRGBA(image.Rect(0, 0, 65536, 1))},
		{"too big x", &image.NRGBA{Rect: image.Rect(0, 0, 65536, 65535)}},
		{"too big y", &image.NRGBA{Rect: image.Rect(0, 0, 65535, 65536)}},
		{"too big x/y", &image.NRGBA{Rect: image.Rect(0, 0, 65536, 65536)}},
		{"no width", image.NewNRGBA(image.Rect(0, 0, 0, 10))},
		// non-canonical image bounds
		{"negative x end", &image.NRGBA{Rect: image.Rectangle{image.Point{0, 0}, image.Point{-10, 20}}}},
		{"negative y end", &image.NRGBA{Rect: image.Rectangle{image.Point{0, 0}, image.Point{10, -20}}}},
		{"negative x/y end", &image.NRGBA{Rect: image.Rectangle{image.Point{0, 0}, image.Point{-10, -20}}}},
		{"reverse x", &image.NRGBA{Rect: image.Rectangle{image.Point{10, 0}, image.Point{0, 20}}}},
		{"reverse y", &image.NRGBA{Rect: image.Rectangle{image.Point{0, 20}, image.Point{10, 0}}}},
		{"reverse x/y", &image.NRGBA{Rect: image.Rectangle{image.Point{10, 20}, image.Point{0, 0}}}},
		// invalid pixel values
		{"redacted white pixel", imageWithPixel(255, 255, 255, 0)},
		{"redacted red pixel", imageWithPixel(255, 0, 0, 0)},
		{"redacted green pixel", imageWithPixel(0, 255, 0, 0)},
		{"redacted blue pixel", imageWithPixel(0, 0, 255, 0)},
		{"redacted dark grey pixel", imageWithPixel(1, 1, 1, 0)},
		{"redacted dark red pixel", imageWithPixel(1, 0, 0, 0)},
		{"redacted dark green pixel", imageWithPixel(0, 1, 0, 0)},
		{"redacted dark blue pixel", imageWithPixel(0, 0, 1, 0)},
		{"partially transparent white pixel", imageWithPixel(255, 255, 255, 1)},
		{"partially transparent red pixel", imageWithPixel(255, 0, 0, 1)},
		{"partially transparent green pixel", imageWithPixel(0, 255, 0, 1)},
		{"partially transparent blue pixel", imageWithPixel(0, 0, 255, 1)},
		{"partially transparent black pixel", imageWithPixel(0, 0, 0, 1)},
		{"partially transparent dark grey pixel", imageWithPixel(1, 1, 1, 1)},
		{"partially transparent dark red pixel", imageWithPixel(1, 0, 0, 1)},
		{"partially transparent dark green pixel", imageWithPixel(0, 1, 0, 1)},
		{"partially transparent dark blue pixel", imageWithPixel(0, 0, 1, 1)}} {
		if err := Validate(tc.img); err == nil {
			t.Errorf("Validate(%s): got no error, want error", tc.name)
		}
	}
}

func TestValidateLarge(t *testing.T) {
	// We don't want to actually allocate 64 GB of RAM, so we test if this
	// reaches the pixel-checking stage (triggering an out-of-bounds panic).
	// Not very clean, but better than nothing.
	img := &image.NRGBA{Pix: []uint8{}, Rect: image.Rect(0, 0, 65535, 65535), Stride: 65535 * 4}

	// catch panic if/when it (hopefully) happens
	defer func() { recover() }()

	err := Validate(img) // should panic

	// if it does not panic:
	t.Errorf("Validate(valid large image): did not panic (error: %q), want it to panic", err)
}

func TestRoot(t *testing.T) {
	for _, tc := range []struct {
		x, y int
		want NodeID
	}{
		{1, 1, NodeID{X: 0, Y: 0, Level: 0}},
		{2, 1, NodeID{X: 0, Y: 0, Level: 1}},
		{4, 1, NodeID{X: 0, Y: 0, Level: 2}},
		{255, 1, NodeID{X: 0, Y: 0, Level: 8}},
		{256, 1, NodeID{X: 0, Y: 0, Level: 8}},
		{257, 1, NodeID{X: 0, Y: 0, Level: 9}},
		{258, 1, NodeID{X: 0, Y: 0, Level: 9}},
		{258, 4, NodeID{X: 0, Y: 0, Level: 9}},
		{1, 1, NodeID{X: 0, Y: 0, Level: 0}},
		{1, 2, NodeID{X: 0, Y: 0, Level: 1}},
		{1, 4, NodeID{X: 0, Y: 0, Level: 2}},
		{1, 255, NodeID{X: 0, Y: 0, Level: 8}},
		{1, 256, NodeID{X: 0, Y: 0, Level: 8}},
		{1, 257, NodeID{X: 0, Y: 0, Level: 9}},
		{1, 258, NodeID{X: 0, Y: 0, Level: 9}},
		{4, 258, NodeID{X: 0, Y: 0, Level: 9}},
		{2, 2, NodeID{X: 0, Y: 0, Level: 1}},
		{4, 4, NodeID{X: 0, Y: 0, Level: 2}},
		{255, 255, NodeID{X: 0, Y: 0, Level: 8}},
		{256, 256, NodeID{X: 0, Y: 0, Level: 8}},
		{257, 257, NodeID{X: 0, Y: 0, Level: 9}},
		{258, 258, NodeID{X: 0, Y: 0, Level: 9}},
	} {
		hi := &HashableImage{img: image.NewNRGBA(image.Rect(0, 0, tc.x, tc.y))}
		if root := hi.Root(); root != tc.want {
			t.Errorf("Root(%dx%d image): got %+v, want %+v", tc.x, tc.y, root, tc.want)
		}
	}
}

func getPattern(invert bool, maxX, maxY uint16) map[NodeID]AreaType {
	// Pattern 1 and 2 are inverted versions of this:
	//
	// . . x . . . . .
	// . . . x . . . .
	// x x . . . . . .
	// x x . . . . . .
	// x x x x . x . x
	// x x x x x . x .
	// x x x x . x . x
	// x x x x x . x .
	//
	// Below, "p1" denotes areas marked with dots, "p2" denotes areas marked with x.
	// These two placeholders are assigned AreaTransparent or AreaSolid depending on which of the two patterns is being tested.

	p1, p2 := AreaSolid, AreaTransparent
	if invert {
		p1, p2 = p2, p1
	}

	result := map[NodeID]AreaType{}

	for n, t := range map[NodeID]AreaType{
		NodeID{0, 0, 3}: AreaMixed,

		NodeID{0, 0, 2}: AreaMixed,
		NodeID{4, 0, 2}: p1,
		NodeID{0, 4, 2}: p2,
		NodeID{4, 4, 2}: AreaMixed,

		NodeID{0, 0, 1}: p1,
		NodeID{2, 0, 1}: AreaMixed,
		NodeID{4, 0, 1}: p1,
		NodeID{6, 0, 1}: p1,

		NodeID{0, 2, 1}: p2,
		NodeID{2, 2, 1}: p1,
		NodeID{4, 2, 1}: p1,
		NodeID{6, 2, 1}: p1,

		NodeID{0, 4, 1}: p2,
		NodeID{2, 4, 1}: p2,
		NodeID{4, 4, 1}: AreaMixed,
		NodeID{6, 4, 1}: AreaMixed,

		NodeID{0, 6, 1}: p2,
		NodeID{2, 6, 1}: p2,
		NodeID{4, 6, 1}: AreaMixed,
		NodeID{6, 6, 1}: AreaMixed,

		NodeID{0, 0, 0}: p1,
		NodeID{1, 0, 0}: p1,
		NodeID{2, 0, 0}: p2,
		NodeID{3, 0, 0}: p1,
		NodeID{4, 0, 0}: p1,
		NodeID{5, 0, 0}: p1,
		NodeID{6, 0, 0}: p1,
		NodeID{7, 0, 0}: p1,

		NodeID{0, 1, 0}: p1,
		NodeID{1, 1, 0}: p1,
		NodeID{2, 1, 0}: p1,
		NodeID{3, 1, 0}: p2,
		NodeID{4, 1, 0}: p1,
		NodeID{5, 1, 0}: p1,
		NodeID{6, 1, 0}: p1,
		NodeID{7, 1, 0}: p1,

		NodeID{0, 2, 0}: p2,
		NodeID{1, 2, 0}: p2,
		NodeID{2, 2, 0}: p1,
		NodeID{3, 2, 0}: p1,
		NodeID{4, 2, 0}: p1,
		NodeID{5, 2, 0}: p1,
		NodeID{6, 2, 0}: p1,
		NodeID{7, 2, 0}: p1,

		NodeID{0, 3, 0}: p2,
		NodeID{1, 3, 0}: p2,
		NodeID{2, 3, 0}: p1,
		NodeID{3, 3, 0}: p1,
		NodeID{4, 3, 0}: p1,
		NodeID{5, 3, 0}: p1,
		NodeID{6, 3, 0}: p1,
		NodeID{7, 3, 0}: p1,

		NodeID{0, 4, 0}: p2,
		NodeID{1, 4, 0}: p2,
		NodeID{2, 4, 0}: p2,
		NodeID{3, 4, 0}: p2,
		NodeID{4, 4, 0}: p1,
		NodeID{5, 4, 0}: p2,
		NodeID{6, 4, 0}: p1,
		NodeID{7, 4, 0}: p2,

		NodeID{0, 5, 0}: p2,
		NodeID{1, 5, 0}: p2,
		NodeID{2, 5, 0}: p2,
		NodeID{3, 5, 0}: p2,
		NodeID{4, 5, 0}: p2,
		NodeID{5, 5, 0}: p1,
		NodeID{6, 5, 0}: p2,
		NodeID{7, 5, 0}: p1,

		NodeID{0, 6, 0}: p2,
		NodeID{1, 6, 0}: p2,
		NodeID{2, 6, 0}: p2,
		NodeID{3, 6, 0}: p2,
		NodeID{4, 6, 0}: p1,
		NodeID{5, 6, 0}: p2,
		NodeID{6, 6, 0}: p1,
		NodeID{7, 6, 0}: p2,

		NodeID{0, 7, 0}: p2,
		NodeID{1, 7, 0}: p2,
		NodeID{2, 7, 0}: p2,
		NodeID{3, 7, 0}: p2,
		NodeID{4, 7, 0}: p2,
		NodeID{5, 7, 0}: p1,
		NodeID{6, 7, 0}: p2,
		NodeID{7, 7, 0}: p1,
	} {
		if n.X <= maxX && n.Y <= maxY {
			result[n] = t
		}
	}
	return result
}

func TestNodeType(t *testing.T) {
	// For the 7x7 pattern, the last quadrant is no longer mixed!
	pattern71 := getPattern(false, 6, 6)
	pattern71[NodeID{6, 6, 1}] = AreaSolid
	pattern72 := getPattern(true, 6, 6)
	pattern72[NodeID{6, 6, 1}] = AreaTransparent

	for _, tc := range []struct {
		name           string
		pattern        map[NodeID]AreaType
		wantedWantSize int // number of valid nodes (self-test for the test)
	}{
		{"8x8_pattern1", getPattern(false, 7, 7), 8*8 + 4*4 + 2*2 + 1},
		{"8x8_pattern2", getPattern(true, 7, 7), 8*8 + 4*4 + 2*2 + 1},
		{"5x8_pattern1", getPattern(false, 4, 7), 5*8 + 3*4 + 2*2 + 1},
		{"5x8_pattern2", getPattern(true, 4, 7), 5*8 + 3*4 + 2*2 + 1},
		{"8x5_pattern1", getPattern(false, 7, 4), 5*8 + 3*4 + 2*2 + 1},
		{"8x5_pattern2", getPattern(true, 7, 4), 5*8 + 3*4 + 2*2 + 1},
		{"7x7_pattern1", pattern71, 7*7 + 4*4 + 2*2 + 1},
		{"7x7_pattern2", pattern72, 7*7 + 4*4 + 2*2 + 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if len(tc.pattern) != tc.wantedWantSize {
				t.Fatalf("Invalid test data, got %d values, want %d values", len(tc.pattern), tc.wantedWantSize)
			}
			h, err := HashableImageFromFile("../testdata/small/" + tc.name + ".png")
			if err != nil {
				t.Fatalf("Failed to open test data file: %s", err)
			}
			for n, want := range tc.pattern {
				if got := h.NodeType(n); got != want {
					t.Errorf("NodeType(%+v): got %+v, want %+v", n, got, want)
				}
			}
		})
	}
}

func TestHashPixel(t *testing.T) {
	h, err := HashableImageFromFile("../testdata/noise-redacted.png")
	if err != nil {
		t.Fatalf("Failed to open test data file: %s", err)
	}
	dummyKey := Key{0, 0, 0, 0, 1, 1, 1, 1, 2, 2, 2, 2, 3, 3, 3, 3, 4, 4, 4, 4, 5, 5, 5, 5, 6, 6, 6, 6, 7, 7, 7, 7}
	hash, err := h.hashPixel(NodeID{0, 0, 0}, &dummyKey)
	t.Errorf("not implemented %v %v", hash, err)
	hash, err = h.hashPixel(NodeID{17, 19, 0}, &dummyKey)
	t.Errorf("not implemented %v %v", hash, err)
}

/* TODO
hashable_image.go:

 - hashPixel: error cases, manually computed value
 - children: (literal) edge cases
 - hashableimagefromX - validation failures, errors
*/

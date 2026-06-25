package main

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"io"
	"math/bits"
	"os"
)

//go:generate stringer -type=AreaType
type AreaType int

const (
	// All pixels transparent.
	AreaTransparent AreaType = iota
	// All pixels opaque.
	AreaSolid
	// Some pixels opaque, some pixels transparent, no pixels invalid.
	AreaMixed
	// Validate() ensures we do not have to consider invalid pixels
	// (e.g. opacity neither 0 nor 255, or opacity 0 but non-0 pixel values).
)

// A hashable image. All functions assume that the image passes Validate().
type HashableImage struct {
	img *image.NRGBA
}

// Validate ensures that the image is:
//   - not nil
//   - between 1 and 65535 (inclusive) pixels horizontally and vertically
//   - the image bounds are canonical, with (0, 0) as the origin
//   - all pixels are either
//     a) fully transparent with no color data (black), or
//     b) fully opaque
func Validate(img *image.NRGBA) error {
	if img == nil {
		return errors.New("image is nil")
	}

	if (img.Bounds().Min != image.Point{0, 0}) {
		return errors.New("nonzero image origin")
	}

	x, y := img.Bounds().Dx(), img.Bounds().Dy()
	if x < 1 || y < 1 || x >= (1<<16) || y >= (1<<16) {
		return fmt.Errorf("invalid image size (%d x %d)", x, y)
	}

	// Defense in depth asserts; should never happen.
	if img.Bounds().Max.X != img.Bounds().Dx() || img.Bounds().Max.Y != img.Bounds().Dy() {
		panic("image bounds do not match size, should not be possible")
	}
	if img.Bounds() != img.Bounds().Canon() {
		panic("non canonical image bounds, should not be possible")
	}

	// TODO check speed difference of swapping X and Y here and elsewhere
	for x := 0; x < img.Bounds().Dx(); x++ {
		for y := 0; y < img.Bounds().Dy(); y++ {
			c := img.NRGBAAt(x, y)
			switch c.A {
			case 0:
				if c.R != 0 || c.G != 0 || c.B != 0 {
					return fmt.Errorf("nonzero color value in transparent pixel at (%d, %d)", x, y)
				}
			case 255:
				// OK
			default:
				return fmt.Errorf("partially transparent pixel with alpha=%d at (%d, %d)", c.A, x, y)
			}
		}
	}

	return nil
}

// NodeType determines if pixels in a node are all solid, all transparent, or
// mixed. Behavior on images that don't pass Validate() is undefined.
func (h *HashableImage) NodeType(node NodeID) AreaType {
	if node.Level == 0 {
		c := h.img.NRGBAAt(int(node.X), int(node.Y))
		if c.A == 0xff {
			return AreaSolid
		} else {
			return AreaTransparent
		}
	}

	seenSolid := false
	seenTransparent := false

	for _, c := range h.children(node) {
		switch h.NodeType(c) {
		case AreaMixed:
			seenTransparent = true
			seenSolid = true
		case AreaTransparent:
			seenTransparent = true
		case AreaSolid:
			seenSolid = true
		}
		if seenTransparent && seenSolid {
			return AreaMixed
		}
	}

	switch {
	case seenTransparent && !seenSolid:
		return AreaTransparent
	case seenSolid && !seenTransparent:
		return AreaSolid
	default:
		panic("unexpected state in NodeType (no children?)")
	}
}

// Root returns the root node for the image.
func (h *HashableImage) Root() NodeID {
	// Level 0 = individual pixels
	// Level 1 = 2x2
	// Level 2 = 4x4
	// Level 3 = 8x8
	// The biggest dimension determines how many levels there are
	x, y := h.img.Bounds().Dx(), h.img.Bounds().Dy()
	max := x
	if y > x {
		max = y
	}
	// We're basically trying to calculate log2(max). This seems like the easiest
	// way to do that for an integer. max-1 because 2**n already needs n+1 bits.
	maxLevel := bits.Len(uint(max - 1))

	return NodeID{X: 0, Y: 0, Level: uint8(maxLevel)}
}

func (h *HashableImage) hashPixel(node NodeID, blinder *Key) (Hash, error) {
	x, y := int(node.X), int(node.Y)
	c := h.img.At(x, y).(color.NRGBA)
	if c.A != 0xff {
		return Hash{}, fmt.Errorf("tried to hash non-opaque pixel (%d, %d)", x, y)
	}
	if blinder == nil {
		return Hash{}, fmt.Errorf("tried to hash pixel (%d, %d) without a blinder value", x, y)
	}

	// The hash.Hash writer is guaranteed to never return an error.
	sha := sha256.New()
	sha.Write([]byte("P"))           // Type: Pixel (leaf node)
	sha.Write(node.ToBinary())       // Position (using full node ID for simplicity).
	sha.Write(blinder[:])            // Blinder value
	sha.Write([]byte{c.R, c.G, c.B}) // Pixel value
	var hVal Hash
	// sha.Sum appends to the provied slice. Because we need an array and not a
	// slice, we allocate a sufficiently sized array, and slice it to create a
	// slice with len 0 and sufficient capacity, then let sha.Sum fill it (and
	// thus the backing array).
	sha.Sum(hVal[0:0])
	return hVal, nil
}

// Returns a slice of valid (in-bounds) children for a node.
// A child node is valid as long as it contains at least one image pixel.
// Children are returned left-to-right, row by row:
//
//	0 1
//	2 3
func (h *HashableImage) children(parent NodeID) []NodeID {
	if parent.Level == 0 {
		panic("Tried to get children for leaf node.")
	}
	childLevel := parent.Level - 1
	childSize := uint16(1 << childLevel)

	valid := make([]NodeID, 0, 4)
	for _, n := range []NodeID{
		NodeID{Level: childLevel, X: parent.X, Y: parent.Y},
		NodeID{Level: childLevel, X: parent.X, Y: parent.Y + childSize},
		NodeID{Level: childLevel, X: parent.X + childSize, Y: parent.Y},
		NodeID{Level: childLevel, X: parent.X + childSize, Y: parent.Y + childSize},
	} {
		if int(n.X) < h.img.Bounds().Dx() && int(n.Y) < h.img.Bounds().Dy() {
			valid = append(valid, n)
		}
	}
	return valid
}

func (h *HashableImage) Write(w io.Writer) error {
	return png.Encode(w, h.img)
}

// HashableImageFromFile loads an image from a file, validates it, and creates
// a HashableImage object for that image.
func HashableImageFromFile(f string) (*HashableImage, error) {
	reader, err := os.Open(f)
	if err != nil {
		return nil, err
	}
	defer reader.Close()
	return HashableImageFromReader(reader)
}

// HashableImageFromReader loads an image from an io.Reader, validates it, and
// creates a HashableImage object for that image.
func HashableImageFromReader(reader io.Reader) (*HashableImage, error) {
	src, _, err := image.Decode(reader)
	if err != nil {
		return nil, err
	}

	srcRect := src.Bounds().Canon()
	m := image.NewNRGBA(image.Rect(0, 0, srcRect.Dx(), srcRect.Dy()))
	background := color.RGBA{0, 0, 0, 0}
	draw.Draw(m, m.Bounds(), &image.Uniform{background}, image.ZP, draw.Src)
	draw.Draw(m, m.Bounds(), src, srcRect.Min, draw.Over)

	if err := Validate(m); err != nil {
		return nil, err
	}

	return &HashableImage{m}, nil
}

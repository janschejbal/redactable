package main

import (
	"archive/zip"
	"fmt"
	"image"
	"os"
	"strings"
)

type redactor struct {
	orig     *Hasher
	redacted *HashableImage
	nodeData NodeDataWriter
}

func (r *redactor) redactNode(node NodeID, k *Key) error {
	newNodeType := r.redacted.NodeType(node)

	if k == nil { // node is not revealed through parent
		switch r.orig.NodeType(node) { // Check the type of the node in the *original* image!
		case AreaTransparent:
			// Original image was transparent. Current image must also be
			// transparent.
			if newNodeType != AreaTransparent {
				return fmt.Errorf("Image is less redacted than original: Node %s of the original image is transparent, corresponding node of the redacted image is not.", node)
			}
			// Hash of the area will be fetched and emitted below. This is ensured by
			// newNodeType == AreaTransparent.
		case AreaSolid:
			// Original area revealed -> we know this key!
			kv, err := r.orig.nodeData.getNodeKey(node)
			if err != nil {
				return err
			}
			k = &kv
		case AreaMixed:
			// key/hash lookups will happen after recursion.
		}
	}

	// - If we're in an originally-solid area, we have the key now.
	// - If we're in a originally-mixed or transparent area, the keys needed to
	//   hash it are still on the original images' key list.

	switch newNodeType { // Check the type of the *redacted* node!
	case AreaTransparent:
		// Area is hidden in the new image (may have been hidden in original
		// already; doesn't matter). Get and emit original node hash.
		h, err := r.orig.hashNode(node, k)
		if err != nil {
			return err
		}
		if err := r.nodeData.addNodeHash(node, h); err != nil {
			return fmt.Errorf("failed to write node data (hash at %s): %s", node, err)
		}
	case AreaSolid:
		// Area is revealed in the new image; emit the key.
		if k == nil {
			return fmt.Errorf("Attempted to reveal node %s without knowing node key", node)
		}
		if err := r.nodeData.addNodeKey(node, *k); err != nil {
			return fmt.Errorf("failed to write node data (key at %s): %s", node, err)
		}
	case AreaMixed:
		// Area is mixed. Recurse, deriving child keys if we already have the key.
		for _, c := range r.redacted.children(node) {
			if err := r.redactNode(c, deriveKey(k, c)); err != nil {
				return err
			}
		}
	}
	return nil
}

// oimg = original image, rimg = redacted image
func preRedactionChecks(oimg, rimg *image.NRGBA) error {
	// check image sizes match.
	// We check for precise equality (==) not .Eq, because .Eq() considers all empty rectangles equal.
	if oimg.Bounds() != rimg.Bounds() {
		return fmt.Errorf("Original and redacted image size mismatch (orig=%v, redacted=%v)", oimg.Bounds(), rimg.Bounds())
	}

	// check image contents match (ignoring transparent pixels in new image)
	for x := 0; x < oimg.Bounds().Dx(); x++ {
		for y := 0; y < oimg.Bounds().Dy(); y++ {
			oc := oimg.NRGBAAt(x, y)
			rc := rimg.NRGBAAt(x, y)
			redactedTransparent := rc.R == 0 && rc.G == 0 && rc.B == 0 && rc.A == 0
			if (!redactedTransparent) && oc != rc {
				return fmt.Errorf("Redacted image contradicts original image at (%d, %d): original %v != redacted %v. Redactions must be fully transparent with all color values 0.",
					x, y, oc, rc)
			}
		}
	}
	return nil
}

func cmdRedact(origName string, redactedImageName string, outputName string, overwrite bool) {
	const extRedacted = ".redacted.zip"
	if !strings.HasSuffix(outputName, extRedacted) {
		outputName += extRedacted
	}
	if !overwrite {
		checkNotExists(outputName)
	}

	z, err := Load(origName)
	check(err, fmt.Sprintf("Could not open original file %s", origName))
	defer z.Close()

	redacted, err := HashableImageFromFile(redactedImageName)
	check(err, fmt.Sprintf("Could not load redacted image %s", redactedImageName))

	orig, err := z.Hasher()
	check(err, fmt.Sprintf("Could not load original file %s", origName))

	// Images are guaranteed to be verified by their loading procedures.

	check(preRedactionChecks(orig.img, redacted.img), "Pre-redaction checks failed")

	zf, err := os.Create(outputName)
	check(err, "Failed to create output file")
	defer zf.Close() // Close file if we return early due to an error.
	zw := zip.NewWriter(zf)
	defer zw.Close() // Close file if we return early due to an error.

	check(AddReadme(zw), "Failed to add README file to output file")

	nw, err := NodesToZIP(zw)
	check(err, "Failed to create node data file inside output file")

	r := &redactor{orig: orig, redacted: redacted, nodeData: nw}

	// Actual redaction (and writing of node data) happens here
	check(r.redactNode(redacted.Root(), nil), "Redaction failed")

	// Write normalized redacted image.
	iw, err := zw.CreateHeader(&zip.FileHeader{Name: imageFileName, Method: zip.Store})
	check(err, "Failed to create image inside output file")
	check(redacted.Write(iw), "Failed to write output image")

	check(z.CopyCopyable(zw), "Failed to copy required files")

	check(zw.Close(), "Failed to finalize output file")
	check(zf.Close(), "Failed to close output file")
	// Deferred closes will fail if we get here; we ignore that.
}

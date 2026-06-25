package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/binary"
	"hash"

	"golang.org/x/crypto/hkdf"
)

// TODO PICK ONE
func deriveKey(parentKey *Key, childNode NodeID) *Key {
	if parentKey == nil {
		return nil
	}
	// Identical to HKDF.Expand: https://play.golang.org/p/tXefm5PFMr5
	// However, significantly faster (e.g. 75 seconds vs. 90 seconds *overall*)!
	kdf := hmac.New(sha256.New, parentKey[:])
	kdf.Write(childNode.ToBinary())
	kdf.Write([]byte{0x01}) // for compatibility with HKDF.Expand
	var childKey Key
	kdf.Sum(childKey[0:0]) // see comment in hashPixel for explanation
	return &childKey
}

func deriveKeyOptimized(kdf hash.Hash, childNode NodeID) *Key { // NOT THREADSAFE!
	if kdf == nil {
		return nil
	}
	// By passing in a pre-initialized hmac hasher, we can avoid re-initializing
	// it for each tile and gain about 10% performance over raw hmac.New().
	kdf.Reset()
	kdf.Write(childNode.ToBinary())
	kdf.Write([]byte{0x01}) // for compatibility with HKDF.Expand
	var childKey Key
	kdf.Sum(childKey[0:0]) // see comment in hashPixel for explanation
	return &childKey
}

// TODO move to test code
func deriveKeyHkdf(parentKey *Key, childNode NodeID) *Key {
	if parentKey == nil {
		return nil
	}
	r := hkdf.Expand(sha256.New, parentKey[:], childNode.ToBinary())
	var childKey Key
	r.Read(childKey[:])
	return &childKey
}

type Hasher struct {
	HashableImage
	nodeData NodeDataReader
}

func (h *Hasher) hashNode(node NodeID, k *Key) (Hash, error) {
	if k == nil { // node is not revealed through parent
		switch h.NodeType(node) {
		case AreaTransparent:
			// Since we verified that there is no image data, we do not check the
			// hash for this part of the image, and return the provided value to be
			// able to correctly compute the overall hash. It is critical that we
			// only do this for areas that we have confirmed to be transparent: If
			// an attacker could trigger this code path for a non-transparent area,
			// the overall hash would match even if the content was modified!
			return h.nodeData.getNodeHash(node)
		case AreaSolid:
			// All pixels underneath this node are solid; the key for this node
			// should be available, and child nodes should be revealed through keys
			// derived from this key.
			kv, err := h.nodeData.getNodeKey(node)
			if err != nil {
				return Hash{}, err
			}
			k = &kv
		case AreaMixed:
			// key/hash lookups will happen after recursion.
		}
	}

	if node.Level == 0 {
		return h.hashPixel(node, k)
	}

	sha := sha256.New()
	sha.Write([]byte("I"))     // Type: Intermediate node
	sha.Write(node.ToBinary()) // Node ID

	// Child hashes

	// Optimized variant:
	//     var kdf hash.Hash
	//     if k != nil {
	//       kdf = hmac.New(sha256.New, k[:])
	//     }
	// Further possible optimization: Parallelization
	for _, c := range h.children(node) {
		ch, err := h.hashNode(c, deriveKey(k, c))
		// Optimized: ch, err := h.hashNode(c, deriveKeyOptimized(kdf, c))
		if err != nil {
			return Hash{}, err
		}
		sha.Write(ch[:])
	}

	var hVal Hash
	sha.Sum(hVal[0:0]) // see comment in hashPixel for explanation
	return hVal, nil
}

func (h *Hasher) Hash() (Hash, error) {
	// The final image hash consists of a hash over a metadata section which
	// contains version information, the image size, and the root of the Merkle
	// quad-tree.

	sizes := make([]byte, 4)
	binary.BigEndian.PutUint16(sizes[0:2], uint16(h.img.Bounds().Dx()))
	binary.BigEndian.PutUint16(sizes[2:4], uint16(h.img.Bounds().Dy()))

	rootHash, err := h.hashNode(h.Root(), nil)
	if err != nil {
		return Hash{}, err
	}

	sha := sha256.New()
	sha.Write([]byte("M"))         // Type: Metadata
	sha.Write([]byte(versionCode)) // identifier
	sha.Write([]byte("\n"))        // separator after identifier
	sha.Write(sizes)               // Image size
	sha.Write(rootHash[:])         // Root hash
	var hVal Hash
	sha.Sum(hVal[0:0]) // see comment in hashPixel for explanation
	return hVal, nil
}

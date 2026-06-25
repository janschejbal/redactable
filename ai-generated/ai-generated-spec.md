# WARNING - AI GENERATED

This file is AI generated and not reviewed. See README!

# Redactable Hash — Format Specification (RedactableHashQuadtreeV1)

Specification reverse-engineered from the reference Go implementation
(`github.com/janschejbal/redactable`). Where the code and its comments
disagree, the code is normative. All hashes are SHA-256; all keys, blinders,
and hash values are exactly 32 bytes. Multi-byte integers are big-endian.

## 1. Image model

* Pixel format: 8-bit non-premultiplied RGBA (Go `NRGBA`).
* Dimensions: `1 <= W <= 65535`, `1 <= H <= 65535`. Origin is (0,0); x grows
  right, y grows down.
* Every pixel must be either **opaque** (`A = 255`, any RGB) or **redacted**
  (`R = G = B = A = 0`). Any other pixel (partial alpha, or `A = 0` with
  nonzero RGB) makes the image invalid.
* The hash is computed over **decoded pixels**, never over file bytes.
  Canonicalization in the reference implementation: decode, composite over a
  fully transparent black background with source-over (this forces the RGB of
  any `A = 0` pixel to 0), reduce to 8-bit NRGBA, then validate. A compatible
  implementation must produce identical 8-bit pixel values for any image it
  accepts.
* The reference verifier accepts anything Go's `image.Decode` sniffs as PNG
  *or JPEG* for the archive image. For interoperability and determinism, a
  compatible implementation SHOULD write only PNG and SHOULD reject non-PNG
  payloads (JPEG decoding is not bit-exact across decoders).

## 2. Quad-tree structure

### 2.1 Node identifiers

A node is `(X: uint16, Y: uint16, L: uint8)` covering the square
`[X, X + 2^L) x [Y, Y + 2^L)`. `L = 0` is a single pixel. Nodes are grid
aligned: `X` and `Y` are always multiples of `2^L` by construction.

Binary serialization `NodeID` (5 bytes), used inside all hash/KDF inputs:

```
X (2 bytes BE) || Y (2 bytes BE) || L (1 byte)
```

### 2.2 Root

`X = Y = 0`, `L = ceil(log2(max(W, H)))`, computed as
`bitlen(max(W,H) - 1)`; a 1x1 image has root level 0 (the root is the pixel).
The root square may extend past the image (non-square / non-power-of-two
images); see 2.4.

### 2.3 Children — order is normative

For node `(X, Y, L)` with `L > 0` and `s = 2^(L-1)`, the children are
enumerated in exactly this order:

```
1. (X,     Y,     L-1)   top-left
2. (X,     Y + s, L-1)   bottom-left
3. (X + s, Y,     L-1)   top-right
4. (X + s, Y + s, L-1)   bottom-right
```

(Top-left, **bottom-left**, top-right, bottom-right — *not* row-major. The
comment in the reference source claims row-major order and is wrong.)

### 2.4 Out-of-bounds pruning

A child is **omitted entirely** if and only if its top-left corner lies
outside the image, i.e. `X >= W` or `Y >= H`. Children that partially overlap
the image are kept (pruning recurses inside them). There is no padding and
there are no placeholder values: an intermediate hash simply has between 1
and 4 child hashes, and pixels outside `W x H` are never hashed and never get
keys. (This deviates from the padding described in the defensive
publication.)

### 2.5 Node type (derived from the image)

* `L = 0`: **Solid** if `A = 255`, else **Transparent**.
* `L > 0`: **Solid** if all in-bounds pixels under it are opaque,
  **Transparent** if all are redacted, otherwise **Mixed**.

## 3. Key derivation

* Root key: 32 bytes from a CSPRNG, generated once per `create`.
* Child key: `childKey = HMAC-SHA256(key = parentKey,
  msg = NodeID(child) || 0x01)`. This equals
  `HKDF-Expand(SHA-256, PRK = parentKey, info = NodeID(child), len = 32)`.
* The key of a level-0 node is that pixel's **blinder**.

Knowing a node's key reveals all keys/blinders beneath it and nothing about
its siblings or ancestors.

## 4. Hash computation

* Pixel (leaf, `L = 0`, must be opaque):

  ```
  H = SHA256( "P" || NodeID || blinder[32] || R || G || B )
  ```

  Alpha is not included (it is always 255 for hashed pixels).

* Intermediate (`L > 0`):

  ```
  H = SHA256( "I" || NodeID || H(child_1) || ... || H(child_k) )
  ```

  Children in the order of 2.3, omitted (out-of-bounds) children contribute
  nothing; `1 <= k <= 4`.

* Final ("Redactable Hash"):

  ```
  H_final = SHA256( "M" || "RedactableHashQuadtreeV1" || 0x0A
                        || W (2 bytes BE) || H (2 bytes BE)
                        || H(root) )
  ```

* Display / text form: `"R"` + 64 lowercase hex characters.

## 5. The `node.data` stream

A flat concatenation of 32-byte values with **no** node IDs, tags, lengths,
or counts. Meaning and order are defined entirely by a deterministic
depth-first pre-order traversal of the quad-tree of the image stored in the
*same archive*:

```
visit(node, inheritedKey):
  if inheritedKey == nil:
    switch NodeType(node):           # from the archive's image
      Transparent: consume 32 bytes  -> H(node); do NOT recurse; return
      Solid:       consume 32 bytes  -> key for node; treat as inheritedKey
      Mixed:       for each child (order 2.3):
                     visit(child, nil)
                   H(node) = intermediate hash; return
  # inheritedKey is now set (read here or derived by parent):
  if L == 0:  H(node) = pixel hash with blinder = key
  else:       for each child: visit(child, derive(key, child))
              H(node) = intermediate hash
```

Verification runs `visit(root, nil)`, computes `H_final`, and compares it to
the stored hash.

Consequences:

* Exactly one 32-byte value is consumed per **maximal uniform region**
  ("boundary node": the topmost node that is entirely Solid or entirely
  Transparent and is not under a Solid ancestor), in pre-order.
* A freshly created (unredacted) file's stream is exactly 32 bytes: the root
  key. A fully redacted file's stream is exactly 32 bytes: the root hash.
* The reference implementation ignores trailing bytes after the traversal.
  A compatible implementation SHOULD verify the stream is exactly consumed
  (and MAY treat trailing data as an error or a warning).
* Transparent pixels can never legitimately appear under a node whose key is
  in the stream; encountering one during traversal is a verification error.

## 6. Archive container (ZIP)

| Entry              | Content                                                              |
|--------------------|----------------------------------------------------------------------|
| `image.png`        | PNG encoding of the canonical (normalized) image                     |
| `node.data`        | Stream per section 5                                                 |
| `hash.txt`         | `"R"` + 64 hex chars of `H_final`, **no trailing newline** (65 bytes) |
| `hash-version.txt` | Exactly `RedactableHashQuadtreeV1`                                    |
| `README.txt`       | Informational; present only in files produced by `redact`; ignored   |

* The reference writer stores all entries uncompressed (method Store); the
  reader accepts any compression method.
* The reference reader uses the **first** central-directory entry matching a
  name. A robust implementation SHOULD reject archives with duplicate entry
  names.
* `hash-version.txt` is checked for exact equality before anything else.
* `hash.txt` parsing: length must be 65, first byte `R`, remainder hex
  (uppercase is tolerated by the reference reader; emit lowercase).

## 7. Creating a redactable file

1. Load and canonicalize the input image; it must contain **no** transparent
   pixels (root node type must be Solid).
2. Generate the root key; reject keys whose bytes are all identical (PRNG
   sanity check).
3. Compute `H_final` with the root key.
4. Write the archive: `image.png` (re-encoded canonical image), `node.data`
   = root key (32 bytes), `hash.txt`, `hash-version.txt`.

## 8. Producing a (further) redacted file

Inputs: a source archive (redactable *or* already redacted) and a new image.

Preconditions: identical dimensions; for every pixel, the new pixel either
equals the source pixel exactly (all four channels) or is `(0,0,0,0)`.
Pixels transparent in the source must remain transparent (a Transparent
source node whose corresponding new node is not Transparent is an error —
unredaction is impossible).

Emission: depth-first traversal driven by the **new** image's node types,
reading the **source** stream and writing the output stream:

```
redact(node, key):
  if key == nil:
    switch SourceNodeType(node):
      Transparent: pass            # source hash will be read below
      Solid:       key = read key from source stream
      Mixed:       pass            # recursion handles reads deeper down
  switch NewNodeType(node):
    Transparent: emit H(node)      # computed: from key if key != nil,
                                   # otherwise by running section-5 traversal
                                   # on the source image/stream at this node
    Solid:       emit key          # key is guaranteed non-nil here
    Mixed:       for each child (order 2.3):
                   redact(child, derive(key, child))   # derive(nil, .) = nil
```

Because the source stream's read order under this procedure coincides with
the order in which it was originally written, redaction composes: a redacted
file can be redacted again, any number of times.

Output archive: `README.txt`, `node.data` (emitted stream), `image.png`
(re-encoded canonical new image), plus `hash.txt` and `hash-version.txt`
copied verbatim from the source. The redactable hash is unchanged by
redaction.

## 9. Display requirements (security-relevant)

Verifiers must display only the re-decoded, re-encoded canonical image (never
the raw archive bytes), and must render redacted areas with a visually
unmistakable indicator (the reference viewer uses an animated rainbow
background) rather than flat black/white, to prevent letter-shaped redactions
from imitating content. No transparency other than full redaction is allowed
anywhere in the pipeline.

## 10. Worked sizes (sanity checks)

* 1x1 image: root = (0,0,L=0); `node.data` of a fresh file = root key; the
  root key is the blinder; `H_final` hashes `"M" || version || \n || 0x0001
  0x0001 || pixelhash`.
* 800x600 image: root level 10 (1024-square); children at level 9 are the
  (0,0), (0,512), (512,0), (512,512) quarters — all four exist; at deeper
  levels nodes with `X >= 800` or `Y >= 600` are pruned.
* 255x1 image: root level 8; each level-(n) node's bottom and right children
  are pruned whenever their top-left corner falls outside 255x1, so the tree
  degenerates toward a binary tree along the x axis.

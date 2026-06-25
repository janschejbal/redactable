# Redactable Hash

Create and verify Redactable Hash values for images, and produce redacted
versions that provably match this value.

https://www.tdcommons.org/dpubs_series/3999

(c) Jan Schejbal 2020-2026


## What it does

Hashes can be used to prove that a file (e.g. an image) hasn't changed. However, normally, the verifier needs to have the entire image to verify the hash. This system allows you to reveal only *part* of the image, while still proving that the parts that you did reveal match the image that generated the original *redactable hash*.

Some randomness has to be included to keep redacted parts of the image secret. This is generated when you create a *redactable version* of an image. Due to the randomness, two redactable versions of the same image will *not* have the same *redactable hash* value, and to generate redacted versions that can be checked against a hash, you need to have the file containing that redactable version.

## Status

This is an **unfinished prototype**. It demonstrates the concept but **should not be used or relied upon yet**.

The ai-generated/ directory contains an AI-derived spec and a generated reimplementation to validate the accuracy and completeness of the spec (see the ai-generated/README.md for details).

## How it works

### Basic idea

1. A pseudorandom *blinding value* is generated for each pixel.
2. The *pixel hash* is a cryptographic hash (e.g. SHA-256) of the pixel value (color) together with the blinding value.
3. The *redactable hash* of the image is a hash of the *pixel hash* values (together with some metadata).

For pixels that are revealed, the pixel value (color) together with the blinding value are provided, and the verifier calculates the pixel hash. For pixels that are redacted, the *pixel hash* is provided instead.
This allows the verifier to calculate the overall hash value without knowing the pixel values of the redacted pixels.

The blinding value ensures that the verifier cannot guess (brute-force) the value of the redacted pixels: If we simply provided the hash of the pixel value of a redacted pixel, an attacker could simply try all 2^24 possible pixel values to find which one matches the hash.
As we only provide *H(blinding\_value||pixel\_value)* for redacted pixels, without revealing the *blinding value*, the attacker would also need to brute-force the blinding value, which is not possible for sufficiently long blinding values.

### Optimization using key derivation and hash trees

Storing 256 bit (32 byte) blinding values for a 4000x3000 pixel image would require 384 MB of space. To avoid this, we generate a *root key* when creating the *redactable version* of the image, which is used to derive the blinding values.

We then split the image into quarters, and derive the key for each quarter from the root key. Each quarter is repeatedly split into *its* quarters (with keys derived accordingly), until we arrive at individual pixels and their blinding values.

Let's take a 800x600 pixel image as an example. As it is not square and the size is not a power of two, we round up to 1024x1024 (and end up with partial "quarters"). We split it into four quarters (*level 9 nodes*) of 512x512 pixels, split each of them into four quarters (*level 8 nodes*) of 256x256 pixels, etc. until we arrive at quarters (level 1 *nodes*) of 2x2 pixels, and derive the blinding values for the individual pixels.

Likewise, when hashing, we follow the same structure: We calculate the hash of each *level 1 node* by hashing the four pixel hashes together. Then we calculate the hash of each *level 2 node* by hashing together hashes of the four *level 1 nodes* that form that node, etc. - until we arrive at a single node that represents the entire contents of the image.

We can now take a shortcut when creating a redacted version: If all pixels underneath a node are *revealed*, we provide the *key* for that node (along with the pixel values). If all pixels underneath a node are *redacted*, we provide the *hash* for that node. This avoids the need to share the individual blinding values or pixel hashes in most cases, and drastically reduces the amount of data that we need to store both for the original, full *redactable* version (just the root key + the image itself) and for the redacted versions of the image.

### Technical notes

At each level, some additional metadata (e.g. node/pixel positions, node level, node type) is included in the hash calculation, and the final hash includes metadata like the size of the image. It is likely that not all of this is required, but it makes it easier to reason about (and rule out) various Merkle tree vulnerabilities (e.g. attempts to create an image with a different shape matching the same hash).

There is little difference between a *redactable* and *redacted* image. A redacted version can be used to create a *more* redacted version. A recipient that received a version with an unredacted area/pixels will obviously be able to retain or derive the blinder values for these pixels (which is irrelevant as they already know those pixel values and could directly disclose them if they wanted) - this is one of the reasons why each redactable image version gets a unique key.

The redactable and redacted image files are zip files containing the image, hashes/keys, and metadata. A PNG is used to store the image, with fully-transparent-black pixels used to indicate redacted areas (no other transparency is allowed). During verification, only the decoded version of the image is considered and a re-encoded version is written for viewing alongside a HTML-based viewer. The viewer uses an animated background to indicate redacted areas, to avoid attacks where e.g. letter-shaped redactions are used to imitate content.

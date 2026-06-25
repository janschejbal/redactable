package main

import (
	"archive/zip"
	"encoding/hex"
	"fmt"
	"io"
	"io/ioutil"
)

const (
	hashFileName        = "hash.txt"
	hashVersionFileName = "hash-version.txt"
	imageFileName       = "image.png"
	nodeDataFileName    = "node.data"
	readmeFileName      = "README.txt"
	// readmeText is defined in embedded_strings.go
)

// TODO refactor into the ZFReader struct?
// HashZIP returns the hash of a redactable image in a redactable image
// archive. If imageOutput is provided, a copy of the hashed image (as
// interpreted by the hasher) is written to it.
func HashZIP(filename string, imageOutput io.Writer) (Hash, error) {
	z, err := Load(filename)
	if err != nil {
		return Hash{}, err
	}
	defer z.Close()

	h, err := z.Hasher()
	if err != nil {
		return Hash{}, err
	}

	calculatedHash, err := h.Hash()
	if err != nil {
		return calculatedHash, err
	}
	if z.StoredHash() != calculatedHash {
		return calculatedHash, fmt.Errorf("calculated hash R%v does not match hash stored in file (R%v)", calculatedHash, z.StoredHash())
	}

	if imageOutput != nil {
		if err := h.Write(imageOutput); err != nil {
			return calculatedHash, err
		}
	}

	return calculatedHash, nil
}

type ZFReader struct {
	zr         *zip.ReadCloser
	storedHash Hash
}

func Load(filename string) (*ZFReader, error) {
	z := new(ZFReader)
	var err error

	z.zr, err = zip.OpenReader(filename)
	if err != nil {
		return nil, err
	}
	// TODO closer!

	// TODO: Version check here or elsewhere?
	storedHashVersion, err := z.ReadString(hashVersionFileName)
	if err != nil {
		return nil, fmt.Errorf("error while loading version data: %s", err)
	}
	if storedHashVersion != versionCode {
		return nil, fmt.Errorf("version mismatch: file version %q, supported version: %q", storedHashVersion, versionCode)
	}

	storedHashString, err := z.ReadString(hashFileName)
	if err != nil {
		return nil, fmt.Errorf("error while loading stored hash: %s", err)
	}
	if len(storedHashString) != 1+2*len(z.storedHash) {
		return nil, fmt.Errorf("error while loading stored hash: invalid length")
	}
	if storedHashString[0] != 'R' {
		return nil, fmt.Errorf("error while loading stored hash: invalid form")
	}
	storedHash, err := hex.DecodeString(storedHashString[1:])
	if err != nil {
		return nil, fmt.Errorf("error while loading stored hash: %s", err)
	}
	copy(z.storedHash[:], storedHash)

	return z, nil
}

func (z *ZFReader) StoredHash() Hash {
	return z.storedHash
}

// Nodes returns a NodeDataReader for the node data in the archive.
// Nodes returns a NodeDataReader that reads node data from a ZIP file, and a
// close function to close the underlying reader. You must call the close
// function once you're done with the reader.
// The returned NodeDataReader does not check node IDs and types.
func (z *ZFReader) Nodes() (nodeReader NodeDataReader, closeFunc func() error, err error) {
	rc, err := z.OpenFile(nodeDataFileName)
	if err != nil {
		return nil, nil, err
	}
	return &ioNodeReader{rc}, rc.Close, nil
}

// Hasher returns a Hasher for the image and node data in the archive.
// TODO: closer
func (z *ZFReader) Hasher() (*Hasher, error) {
	nodes, closer, err := z.Nodes()
	if err != nil {
		return nil, err
	}
	// TODO return closer!
	_ = closer
	ir, err := z.OpenFile(imageFileName)
	if err != nil {
		return nil, err
	}
	defer ir.Close()
	hi, err := HashableImageFromReader(ir)
	if err != nil {
		return nil, err
	}
	return &Hasher{*hi, nodes}, nil
}

// OpenFile returns an io.ReaderCloser for reading the contents of a file
// within the archive.
func (z *ZFReader) OpenFile(name string) (io.ReadCloser, error) {
	for _, f := range z.zr.File {
		if f.Name == name {
			rc, err := f.Open()
			if err != nil {
				return nil, fmt.Errorf("failed to open %s: %s", name, err)
			}
			return rc, nil
		}
	}
	return nil, fmt.Errorf("archive does not contain %s", name)
}

// ReadString returns the contents of a file within the archive as a string.
func (z *ZFReader) ReadString(name string) (string, error) {
	rc, err := z.OpenFile(name)
	if err != nil {
		return "", err
	}
	defer rc.Close()
	buf, err := ioutil.ReadAll(rc)
	if err != nil {
		return "", err
	}
	return string(buf), nil
}

func isCopyable(name string) bool {
	switch {
	case name == hashFileName:
		return true
	case name == hashVersionFileName:
		return true
	default:
		return false
	}
}

// CopyCopyable writes copies of all copyable files to the dest zip.Writer.
func (z *ZFReader) CopyCopyable(dest *zip.Writer) error {
	// TODO: Copy proof, extensions.
	for _, f := range z.zr.File {
		if !isCopyable(f.Name) {
			continue
		}
		dw, err := dest.CreateHeader(&zip.FileHeader{Name: f.Name, Method: f.Method})
		if err != nil {
			return fmt.Errorf("failed to copy %s: %s", f.Name, err)
		}
		sr, err := f.Open()
		if err != nil {
			return fmt.Errorf("failed to copy %s: %s", f.Name, err)
		}
		defer sr.Close()
		if _, err := io.Copy(dw, sr); err != nil {
			return fmt.Errorf("failed to copy %s: %s", f.Name, err)
		}
	}
	return nil
}

func (z *ZFReader) Close() error {
	return z.zr.Close()
}

func AddReadme(zw *zip.Writer) error {
	iw, err := zw.CreateHeader(&zip.FileHeader{Name: readmeFileName, Method: zip.Store})
	if err != nil {
		return err
	}
	iw.Write([]byte(readmeText))
	return nil
}

// NodesToZIP returns a NodeDataWriter that writes the node data to the correct
// file inside the provided ZIP file. The writer will be closed by the next
// call to Create, CreateHeader or Close on the zip.Writer.
// The NodeDataWriter does not store node IDs and types.
func NodesToZIP(zw *zip.Writer) (NodeDataWriter, error) {
	iw, err := zw.CreateHeader(&zip.FileHeader{Name: nodeDataFileName, Method: zip.Store})
	if err != nil {
		return nil, err
	}
	return &ioNodeWriter{iw}, nil
}

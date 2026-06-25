package main

import (
	"bytes"
	"encoding/hex"
	"errors"
	"image"
	"testing"
)

func TestHashToString(t *testing.T) {
	s := Hash{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20, 21, 22, 23, 24, 25, 26, 27, 252, 253, 254, 255}.String()
	want := "000102030405060708090a0b0c0d0e0f101112131415161718191a1bfcfdfeff"
	if s != want {
		t.Errorf("Hash(): got %q, want %q", s, want)
	}
}

func TestNodeIDRect(t *testing.T) {
	for _, tc := range []struct {
		n    NodeID
		want image.Rectangle
	}{
		{NodeID{Level: 0, X: 0, Y: 0}, image.Rect(0, 0, 1, 1)},
		{NodeID{Level: 0, X: 14, Y: 17}, image.Rect(14, 17, 15, 18)},
		{NodeID{Level: 1, X: 0, Y: 0}, image.Rect(0, 0, 2, 2)},
		{NodeID{Level: 1, X: 16, Y: 20}, image.Rect(16, 20, 18, 22)},
		{NodeID{Level: 5, X: 0, Y: 0}, image.Rect(0, 0, 32, 32)},
		{NodeID{Level: 5, X: 128, Y: 192}, image.Rect(128, 192, 160, 224)},
	} {
		got := tc.n.Rect()
		if got != tc.want {
			t.Errorf("NodeID.Rect(%s) = %s, want %s", tc.n, got, tc.want)
		}
	}
}

func TestNodeIDToBinary(t *testing.T) {
	for _, tc := range []struct {
		n    NodeID
		want []byte
	}{
		{NodeID{Level: 0, X: 0, Y: 0}, []byte{0, 0, 0, 0, 0}},
		{NodeID{Level: 0, X: 14, Y: 17}, []byte{0, 14, 0, 17, 0}},
		{NodeID{Level: 1, X: 0, Y: 0}, []byte{0, 0, 0, 0, 1}},
		{NodeID{Level: 1, X: 16, Y: 20}, []byte{0, 16, 0, 20, 1}},
		{NodeID{Level: 5, X: 0, Y: 0}, []byte{0, 0, 0, 0, 5}},
		{NodeID{Level: 5, X: 128, Y: 192}, []byte{0, 128, 0, 192, 5}},
		{NodeID{Level: 2, X: 256*2 + 4, Y: 256*3 + 8}, []byte{2, 4, 3, 8, 2}},
	} {
		got := tc.n.ToBinary()
		if !bytes.Equal(got, tc.want) {
			t.Errorf("NodeID.Rect(%s) = 0x%s, want 0x%s", tc.n, hex.EncodeToString(got), hex.EncodeToString(tc.want))
		}
	}
}

func TestIONodeReaderValid(t *testing.T) {
	k1 := [32]byte{1, 1, 2, 2, 3, 3, 4, 4, 5, 5, 6, 6, 7, 7, 8, 8, 201, 201, 202, 202, 203, 203, 204, 204, 205, 205, 206, 206, 207, 207, 208, 208}
	k2 := [32]byte{5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5}
	buf := []byte{
		1, 1, 2, 2, 3, 3, 4, 4, 5, 5, 6, 6, 7, 7, 8, 8, 201, 201, 202, 202, 203, 203, 204, 204, 205, 205, 206, 206, 207, 207, 208, 208,
		5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5,
	}
	r := bytes.NewReader(buf)
	var nr NodeDataReader
	nr = &ioNodeReader{r}
	got1, err := nr.getNodeHash(NodeID{})
	if err != nil {
		t.Fatalf("ioNodeReader.getNodeHash(): got error %q, want no error", err)
	}
	if got1 != Hash(k1) {
		t.Errorf("ioNodeReader.getNodeHash(): got %v, want %v", got1, Hash(k1))
	}
	got2, err := nr.getNodeKey(NodeID{})
	if err != nil {
		t.Fatalf("ioNodeReader.getNodeKey(): got error %q, want no error", err)
	}
	if got2 != Key(k2) {
		t.Errorf("ioNodeReader.getNodeKey(): got %v, want %v", got2, Key(k2))
	}
}

func TestIONodeReaderPartial(t *testing.T) {
	buf := []byte{
		0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20, 21, 22, 23, 24, 25, 26, 27, 28, 29, 30, // one byte missing here!
	}

	nr := &ioNodeReader{bytes.NewReader(buf)}
	if _, err := nr.getNodeHash(NodeID{}); err == nil {
		t.Errorf("ioNodeReader.getNodeHash(): got no error, want error")
	}

	nr = &ioNodeReader{bytes.NewReader(buf)}
	if _, err := nr.getNodeKey(NodeID{}); err == nil {
		t.Errorf("ioNodeReader.getNodeKey(): got no error, want error")
	}
}

func TestIONodeReaderEmpty(t *testing.T) {
	buf := []byte{}

	nr := &ioNodeReader{bytes.NewReader(buf)}
	if _, err := nr.getNodeHash(NodeID{}); err == nil {
		t.Errorf("ioNodeReader.getNodeHash(): got no error, want error")
	}

	nr = &ioNodeReader{bytes.NewReader(buf)}
	if _, err := nr.getNodeKey(NodeID{}); err == nil {
		t.Errorf("ioNodeReader.getNodeKey(): got no error, want error")
	}
}

var dummyError = errors.New("test dummy error")

type ErrorReader struct{}

func (r ErrorReader) Read(p []byte) (n int, err error) {
	return 0, dummyError
}

func TestIONodeReaderError(t *testing.T) {
	nr := &ioNodeReader{ErrorReader{}}
	if _, err := nr.getNodeKey(NodeID{}); err != dummyError {
		t.Errorf("ioNodeReader.getNodeKey(): got error %q, want %q", err, dummyError)
	}
	if _, err := nr.getNodeHash(NodeID{}); err != dummyError {
		t.Errorf("ioNodeReader.getNodeHash(): got error %q, want %q", err, dummyError)
	}
}

func TestIONodeWriter(t *testing.T) {
	k1 := [32]byte{1, 1, 2, 2, 3, 3, 4, 4, 5, 5, 6, 6, 7, 7, 8, 8, 201, 201, 202, 202, 203, 203, 204, 204, 205, 205, 206, 206, 207, 207, 208, 208}
	k2 := [32]byte{5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5}
	want := []byte{
		1, 1, 2, 2, 3, 3, 4, 4, 5, 5, 6, 6, 7, 7, 8, 8, 201, 201, 202, 202, 203, 203, 204, 204, 205, 205, 206, 206, 207, 207, 208, 208,
		5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5,
	}
	var buf bytes.Buffer
	var nw NodeDataWriter
	nw = &ioNodeWriter{&buf}

	if err := nw.addNodeHash(NodeID{}, Hash(k1)); err != nil {
		t.Fatalf("ioNodeWriter.addNodeHash(): got error %q, want no error", err)
	}

	if err := nw.addNodeKey(NodeID{}, Key(k2)); err != nil {
		t.Fatalf("ioNodeWriter.addNodeKey(): got error %q, want no error", err)
	}

	if !bytes.Equal(buf.Bytes(), want) {
		t.Fatalf("written data: got %v, want %v", buf.Bytes(), want)
	}
}

type ErrorWriter struct{}

func (r ErrorWriter) Write(p []byte) (n int, err error) {
	return 0, dummyError
}

func TestIONodeWriterError(t *testing.T) {
	nw := &ioNodeWriter{ErrorWriter{}}
	if err := nw.addNodeKey(NodeID{}, Key{}); err != dummyError {
		t.Errorf("ioNodeWriter.addNodeKey(): got error %q, want %q", err, dummyError)
	}
	if err := nw.addNodeHash(NodeID{}, Hash{}); err != dummyError {
		t.Errorf("ioNodeWriter.addNodeHash(): got error %q, want %q", err, dummyError)
	}
}

// InMemoryStorage is only used for testing and for storing the root key.
// We still test the other cases to ensure other tests are valid/accurate.

func TestInMemoryNodeStorageValid(t *testing.T) {
	s := NewInMemoryNodeStorage()
	keyNode := NodeID{Level: 17, X: 0, Y: 0}
	key := Key{1, 1, 2, 2, 3, 3, 4, 4, 5, 5, 6, 6, 7, 7, 8, 8, 201, 201, 202, 202, 203, 203, 204, 204, 205, 205, 206, 206, 207, 207, 208, 208}
	hashNode := NodeID{Level: 0, X: 5, Y: 5}
	hash := Hash{91, 91, 92, 92, 93, 93, 94, 94, 5, 5, 6, 6, 7, 7, 8, 8, 201, 201, 202, 202, 203, 203, 204, 204, 205, 205, 206, 206, 207, 207, 208, 208}
	s.addNodeKey(keyNode, key)
	s.addNodeHash(hashNode, hash)
	got1, err := s.getNodeKey(keyNode)
	if err != nil {
		t.Fatalf("InMemoryNodeStorage.getNodeKey: got error %q, want no error", err)
	}
	if got1 != key {
		t.Errorf("InMemoryNodeStorage.getNodeKey: got %v, want %v", got1, key)
	}
	got2, err := s.getNodeHash(hashNode)
	if err != nil {
		t.Fatalf("InMemoryNodeStorage.getNodeHash: got error %q, want no error", err)
	}
	if got2 != hash {
		t.Errorf("InMemoryNodeStorage.getNodeHash: got %v, want %v", got2, hash)
	}
}

func TestInMemoryNodeStorageErrorDetectionEmpty(t *testing.T) {
	node := NodeID{Level: 17, X: 0, Y: 0}
	if _, err := NewInMemoryNodeStorage().getNodeKey(node); err == nil {
		t.Error("Empty InMemoryStorage.getNodeKey: got no error, want error")
	}
	if _, err := NewInMemoryNodeStorage().getNodeHash(node); err == nil {
		t.Error("Empty InMemoryStorage.getNodeHash: got no error, want error")
	}
}

// InMemoryStorage should detect if items are read in the wrong order, or of
// the wrong type.
func TestInMemoryNodeStorageErrorDetectionGetNodeKeyOrder(t *testing.T) {
	s := NewInMemoryNodeStorage()
	dummy := [32]byte{}
	s.addNodeKey(NodeID{Level: 1, X: 0, Y: 0}, Key(dummy))
	s.addNodeKey(NodeID{Level: 3, X: 0, Y: 0}, Key(dummy))
	_, err := s.getNodeKey(NodeID{Level: 3, X: 0, Y: 0})
	if err == nil {
		t.Fatal("InMemoryNodeStorage.GetNodeKey in wrong order: got no error, want error")
	}
}

func TestInMemoryNodeStorageErrorDetectionGetNodeKeyType(t *testing.T) {
	s := NewInMemoryNodeStorage()
	dummy := [32]byte{}
	s.addNodeHash(NodeID{Level: 3, X: 0, Y: 0}, Hash(dummy))
	_, err := s.getNodeKey(NodeID{Level: 3, X: 0, Y: 0})
	if err == nil {
		t.Fatal("InMemoryNodeStorage.GetNodeKey reading wrong type: got no error, want error")
	}
}

func TestInMemoryNodeStorageErrorDetectionGetNodeKeyDupe(t *testing.T) {
	s := NewInMemoryNodeStorage()
	dummy := [32]byte{}
	s.addNodeKey(NodeID{Level: 3, X: 0, Y: 0}, Key(dummy))
	if _, err := s.getNodeKey(NodeID{Level: 3, X: 0, Y: 0}); err != nil {
		t.Fatalf("first InMemoryNodeStorage.GetNodeKey: got error %q, want no error", err)
	}
	if _, err := s.getNodeKey(NodeID{Level: 3, X: 0, Y: 0}); err == nil {
		t.Fatal("second InMemoryNodeStorage.GetNodeKey: got no error, want error")
	}
}
func TestInMemoryNodeStorageErrorDetectionGetNodeHashDupe(t *testing.T) {
	s := NewInMemoryNodeStorage()
	dummy := [32]byte{}
	s.addNodeHash(NodeID{Level: 3, X: 0, Y: 0}, Hash(dummy))
	if _, err := s.getNodeHash(NodeID{Level: 3, X: 0, Y: 0}); err != nil {
		t.Fatalf("first InMemoryNodeStorage.GetNodeHash: got error %q, want no error", err)
	}
	if _, err := s.getNodeHash(NodeID{Level: 3, X: 0, Y: 0}); err == nil {
		t.Fatal("second InMemoryNodeStorage.GetNodeHash: got no error, want error")
	}
}

func TestInMemoryNodeStorageErrorDetectionGetNodeHashOrder(t *testing.T) {
	s := NewInMemoryNodeStorage()
	dummy := [32]byte{}
	s.addNodeHash(NodeID{Level: 1, X: 0, Y: 0}, Hash(dummy))
	s.addNodeHash(NodeID{Level: 3, X: 0, Y: 0}, Hash(dummy))
	_, err := s.getNodeHash(NodeID{Level: 3, X: 0, Y: 0})
	if err == nil {
		t.Fatal("InMemoryNodeStorage.GetNodeHash in wrong order: got no error, want error")
	}
}

func TestInMemoryNodeStorageErrorDetectionGetNodeHashType(t *testing.T) {
	s := NewInMemoryNodeStorage()
	dummy := [32]byte{}
	s.addNodeKey(NodeID{Level: 3, X: 0, Y: 0}, Key(dummy))
	_, err := s.getNodeHash(NodeID{Level: 3, X: 0, Y: 0})
	if err == nil {
		t.Fatal("InMemoryNodeStorage.GetNodeHash reading wrong type: got no error, want error")
	}
}

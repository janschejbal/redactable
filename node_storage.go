package main

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"image"
	"io"
)

const (
	versionCode = "RedactableHashQuadtreeV1"
)

type CryptoValue [sha256.Size]byte
type Hash CryptoValue
type Key CryptoValue

func (h Hash) String() string {
	return hex.EncodeToString(h[:])
}

type NodeID struct {
	// top left coordinate
	X, Y uint16
	// Level (should always be <= 16): implies size is n*n where n = 2**level.
	Level uint8
}

func (n NodeID) Rect() image.Rectangle {
	x, y := int(n.X), int(n.Y)
	s := 1 << n.Level
	return image.Rect(x, y, x+s, y+s)
}

// ToBinary returns a binary representation of this NodeID.
// We're not fulfilling the MarshalBinary interface here because we do not
// return errors.
func (n NodeID) ToBinary() []byte {
	buf := make([]byte, 5)
	binary.BigEndian.PutUint16(buf[0:2], n.X)
	binary.BigEndian.PutUint16(buf[2:4], n.Y)
	buf[4] = n.Level
	return buf
}

func (n NodeID) String() string {
	return fmt.Sprintf("[(%d, %d) level %d]", n.X, n.Y, n.Level)
}

type NodeDataReader interface {
	getNodeKey(NodeID) (Key, error)
	getNodeHash(NodeID) (Hash, error)
}

type NodeDataWriter interface {
	addNodeKey(NodeID, Key) error
	addNodeHash(NodeID, Hash) error
}

// ==========================================================================
// File based node data storage. Optimized for speed and compactness. Does not
// store or check node ID/type data; nodes must be read in exactly the order in
// which they were written or the behavior is undefined.
type ioNodeWriter struct {
	io.Writer
}

func (w *ioNodeWriter) addNodeKey(node NodeID, key Key) error {
	// Node ID is ignored.
	_, err := w.Write(key[:])
	return err
}

func (w *ioNodeWriter) addNodeHash(node NodeID, hash Hash) error {
	// Node ID is ignored.
	_, err := w.Write(hash[:])
	return err
}

type ioNodeReader struct {
	io.Reader
}

func (r *ioNodeReader) getNodeKey(node NodeID) (Key, error) {
	// Node ID is ignored.
	var k Key
	_, err := io.ReadFull(r, k[:])
	return k, err
}

func (r *ioNodeReader) getNodeHash(node NodeID) (Hash, error) {
	// Node ID is ignored.
	var h Hash
	_, err := io.ReadFull(r, h[:])
	return h, err
}

// ==========================================================================
// In memory node data storage. Optimized for testing and debugging, not
// efficiency.

type inMemoryItem struct {
	Node   NodeID
	IsHash bool
	Value  CryptoValue
}

func (n *inMemoryItem) String() string {
	kind := "Key"
	if n.IsHash {
		kind = "Hash"
	}
	return fmt.Sprintf("<%s for node %s>", kind, n.Node)
}

type InMemoryNodeStorage struct {
	itemIndex int
	items     []*inMemoryItem
	nodemap   map[NodeID]*inMemoryItem
}

func NewInMemoryNodeStorage() *InMemoryNodeStorage {
	s := &InMemoryNodeStorage{}
	s.nodemap = make(map[NodeID]*inMemoryItem)
	return s
}

func (s *InMemoryNodeStorage) hasNext() bool {
	return s.itemIndex < len(s.items)
}

func (s *InMemoryNodeStorage) getNodeKey(node NodeID) (Key, error) {
	if !s.hasNext() {
		return Key{}, fmt.Errorf("getNodeKey(%s): No more items. Map value: %s", node, s.nodemap[node])
	}
	item := s.items[s.itemIndex]
	s.itemIndex++
	if item.IsHash || item.Node != node {
		return Key{}, fmt.Errorf("getNodeKey(%s): Next item: %s. Map value: %s", node, item, s.nodemap[node])
	}
	return Key(item.Value), nil // Key() is a type cast.
}

func (s *InMemoryNodeStorage) getNodeHash(node NodeID) (Hash, error) {
	if !s.hasNext() {
		return Hash{}, fmt.Errorf("getNodeHash(%s): No more items. Map value: %s", node, s.nodemap[node])
	}
	item := s.items[s.itemIndex]
	s.itemIndex++
	if !item.IsHash || item.Node != node {
		return Hash{}, fmt.Errorf("getNodeHash(%s): Next item: %s. Map value: %s", node, item, s.nodemap[node])
	}
	return Hash(item.Value), nil // Hash() is a type cast.
}

func (s *InMemoryNodeStorage) add(item *inMemoryItem) {
	s.items = append(s.items, item)
	if old, exists := s.nodemap[item.Node]; exists {
		fmt.Printf("InMemoryNodeStorage: WARNING - new entry %s for node with existing entry %s", item, old)
	}
	s.nodemap[item.Node] = item
}

func (s *InMemoryNodeStorage) addNodeKey(node NodeID, key Key) error {
	s.add(&inMemoryItem{Node: node, IsHash: false, Value: CryptoValue(key)})
	return nil
}

func (s *InMemoryNodeStorage) addNodeHash(node NodeID, hash Hash) error {
	s.add(&inMemoryItem{Node: node, IsHash: true, Value: CryptoValue(hash)})
	return nil
}

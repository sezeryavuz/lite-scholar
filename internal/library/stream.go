package library

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"slices"
)

// StreamBundle emits the same bytes as Canonical(b), one payload at a
// time. It does not create a file, reservation, export or receipt in the store.
func StreamBundle(dst io.Writer, b Bundle) error {
	w := bufio.NewWriterSize(dst, 32<<10)
	write := func(value any) error {
		encoded := Canonical(value)
		_, err := w.Write(encoded[:len(encoded)-1])
		return err
	}
	w.WriteString("{\"hashes\":")
	if err := write(b.Hashes); err != nil {
		return err
	}
	w.WriteString(",\"manifest\":")
	if err := write(b.Manifest); err != nil {
		return err
	}
	if len(b.Omissions) > 0 {
		w.WriteString(",\"omissions\":")
		if err := write(b.Omissions); err != nil {
			return err
		}
	}
	w.WriteString(",\"payloads\":{")
	names := make([]string, 0, len(b.Payloads))
	for k := range b.Payloads {
		names = append(names, k)
	}
	slices.Sort(names)
	for i, k := range names {
		if i > 0 {
			w.WriteByte(',')
		}
		w.Write(JSON(k))
		w.WriteByte(':')
		if err := write(b.Payloads[k]); err != nil {
			return err
		}
	}
	w.WriteString("},\"request\":")
	if err := write(b.Request); err != nil {
		return err
	}
	w.WriteString(",\"schema\":")
	if err := write(b.Schema); err != nil {
		return err
	}
	w.WriteString("}\n")
	return w.Flush()
}
func StreamDigest(b Bundle) (string, error) {
	h := sha256.New()
	err := StreamBundle(h, b)
	return hex.EncodeToString(h.Sum(nil)), err
}

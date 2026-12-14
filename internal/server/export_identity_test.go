// SPDX-License-Identifier: Apache-2.0
package server

import (
	"bytes"
	"encoding/json"
	"github.com/sezeryavuz/lite-scholar/internal/library"
	"testing"
)

func TestExportPreviewIdentity(t *testing.T) {
	c := setup(t)
	body := string(library.JSON(M{"run": "s1", "revision": c.app.Store.Revision(), "audience": "local"}))
	first := c.do("exports", "preview-stable", body)
	var v struct{ ID, Digest string }
	if first.Code != 200 || json.Unmarshal(first.Body.Bytes(), &v) != nil || v.Digest == "" {
		t.Fatal("preview")
	}
	path := "exports/" + v.ID
	confirm := string(library.JSON(M{"digest": v.Digest}))
	result := c.do(path+"/confirm", "confirm-stable", confirm)
	if result.Code != 200 || library.Hash(result.Body.Bytes()) != v.Digest {
		t.Fatal("confirm")
	}
	retry := c.do("exports", "preview-stable", body)
	if retry.Code != 200 || !bytes.Equal(first.Body.Bytes(), retry.Body.Bytes()) {
		t.Error("preview retry returned a different representation")
	}
	if again := c.do(path+"/confirm", "confirm-stable", confirm); again.Code != 200 || !bytes.Equal(again.Body.Bytes(), result.Body.Bytes()) {
		t.Error("confirmation changed")
	}
}

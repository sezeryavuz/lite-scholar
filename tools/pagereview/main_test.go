// SPDX-License-Identifier: Apache-2.0
package main

import (
	"bytes"
	"encoding/json"
	"os/exec"
	"testing"
)

func TestReviewInputs(t *testing.T) {
	// Recreate only the public synthetic inputs. No native reader needed.
	cmd := exec.Command("python3", "-B", "-c", `
import base64, json
from pdf_fixture import fixture
print(json.dumps([base64.b64encode(fixture(i)).decode() for i in range(50)]))
`)
	cmd.Dir = "../../scripts"
	wire, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	docs, err := readSet(bytes.NewReader(wire))
	if err != nil || len(docs) != 50 {
		t.Fatal("fixture mismatch")
	}
	reject := func(input []byte) {
		t.Helper()
		if _, err := readSet(bytes.NewReader(input)); err == nil {
			t.Fatal("unexpected material admitted")
		}
	}
	reject(nil)
	reject(bytes.Repeat([]byte(" "), 1<<20))
	reject(append(wire, '['))
	reject([]byte("[]"))
	reject([]byte("[1]"))
	altered := func() {
		b, err := json.Marshal(docs)
		if err != nil {
			t.Fatal(err)
		}
		reject(b)
	}
	docs[0], docs[49] = docs[49], docs[0]
	altered()
	docs[0], docs[49] = docs[49], docs[0]
	docs[12][90] ^= 1
	altered()
	docs[12][90] ^= 1
	docs[1] = docs[0]
	altered()
}

// SPDX-License-Identifier: Apache-2.0
package library

import (
	"database/sql"
	"encoding/hex"
	"strings"
)

// A withdrawal prevents another automatic acquisition of these exact bytes
// under the affected source identity. Store no title, address or bare file
// checksum in the tombstone. Independently licensed imports remain separate.
func originalMarker(source, native, version, digest string) string {
	return "withdrawn-copy/" + Digest([]string{source, native, version, digest})
}

// SelectedOriginal locates a candidate across saved questions in this library.
// Missing alone permits consideration of a new transfer. Never choose among
// competing editions or open the file until current rights are checked.
func (s *Store) SelectedOriginal(source, native, version, digest string) (Edition, error) {
	if source == "" || native == "" || version == "" || len(digest) != 64 || digest != strings.ToLower(digest) {
		return Edition{}, Invalid
	}
	if _, err := hex.DecodeString(digest); err != nil {
		return Edition{}, Invalid
	}
	s.intake.Lock()
	defer s.intake.Unlock()
	var marked bool
	if s.DB.QueryRow("select exists(select 1 from config where k=?)", originalMarker(source, native, version, digest)).Scan(&marked) != nil {
		return Edition{}, Damaged
	}
	if marked {
		return Edition{}, Denied
	}
	var count int
	var id string
	if s.DB.QueryRow(`select count(*),coalesce(min(id),'') from (
 select id from edition where source=? and native=?
 and json_extract(cast(meta as text),'$.version')=?
 and json_extract(cast(meta as text),'$.original')=? limit 2)`, source, native, version, digest).Scan(&count, &id) != nil {
		return Edition{}, Damaged
	}
	if count == 0 {
		return Edition{}, Missing
	}
	if count != 1 {
		return Edition{}, Conflict
	}
	m, err := s.Edition(id)
	if err == Denied {
		return Edition{}, Denied
	}
	if err != nil || m.Source != source || m.Native != native || m.Version != version || m.Original != digest || m.ID != id || m.Hash == "" {
		return Edition{}, Damaged
	}
	if !m.Rights.Discover || !m.Rights.Retrieve || s.Profile.Version == "hosted-small/1" && !m.Rights.Host {
		return Edition{}, Denied
	}
	return m, nil
}

func rememberOriginal(tx *sql.Tx, m Edition) error {
	if m.Original == "" {
		return nil
	}
	_, err := tx.Exec("insert or ignore into config values(?,1)", originalMarker(m.Source, m.Native, m.Version, m.Original))
	return err
}

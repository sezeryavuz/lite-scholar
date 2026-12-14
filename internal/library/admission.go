// SPDX-License-Identifier: Apache-2.0
package library

import (
	"context"
	"database/sql"
)

// AdmissionReceipt records the reservation. A settlement can use fewer
// bytes or cost more units. Actual totals live in the ledger body.
type AdmissionReceipt struct {
	ID           string
	At           int64
	Host         string
	Bytes, Units int
	Status       string
}

// Read all retained rows in a stable order. A 48-hour sliding interval
// touches at most three UTC days with 144 starts and two files per day.
func admissionRows(ctx context.Context, tx *sql.Tx) ([]AdmissionReceipt, error) {
	rows, e := tx.QueryContext(ctx, "select id,at,host,bytes,units,status from receipts order by id limit 439")
	if e != nil {
		return nil, Damaged
	}
	defer rows.Close()
	var result []AdmissionReceipt
	for rows.Next() {
		var r AdmissionReceipt
		if rows.Scan(&r.ID, &r.At, &r.Host, &r.Bytes, &r.Units, &r.Status) != nil ||
			r.ID == "" || r.Host == "" || r.At <= 0 || r.Bytes <= 0 || r.Bytes > 25*MiB ||
			r.Units < 0 || r.Units > 500 || (r.Status != "reserved" && r.Status != "closed") || len(result) >= 438 {
			return nil, Damaged
		}
		result = append(result, r)
	}
	if rows.Err() != nil {
		return nil, Damaged
	}
	return result, nil
}

func admissionDigest(body []byte, rows []AdmissionReceipt) string {
	return Hash(JSON(struct {
		Body     []byte
		Receipts []AdmissionReceipt
	}{body, rows}))
}

// ReadAdmission binds counters and receipts in one SQLite snapshot. An
// unkeyed checksum detects corruption, not replacement of the whole file.
// Only initial open and a trusted offline copy may read the original format.
func ReadAdmission(ctx context.Context, tx *sql.Tx, allowLegacy bool) ([]byte, []AdmissionReceipt, error) {
	var version, count int
	var body []byte
	if tx.QueryRowContext(ctx, "pragma user_version").Scan(&version) != nil ||
		!(version == 1 || version == 0 && allowLegacy) ||
		tx.QueryRowContext(ctx, "select count(*) from ledger").Scan(&count) != nil || count != 1+version ||
		tx.QueryRowContext(ctx, "select body from ledger where id=1").Scan(&body) != nil || len(body) == 0 {
		return nil, nil, Damaged
	}
	rows, e := admissionRows(ctx, tx)
	if e != nil {
		return nil, nil, e
	}
	if version == 1 {
		var saved string
		if tx.QueryRowContext(ctx, "select body from ledger where id=2").Scan(&saved) != nil || saved != admissionDigest(body, rows) {
			return nil, nil, Damaged
		}
	}
	return body, rows, nil
}

// SaveAdmission runs after receipt changes, before committing their transaction.
func SaveAdmission(tx *sql.Tx, body []byte) error {
	rows, e := admissionRows(context.Background(), tx)
	if e != nil {
		return e
	}
	_, e = tx.Exec("insert or replace into ledger(id,body) values (1,?),(2,?)", body, admissionDigest(body, rows))
	return e
}

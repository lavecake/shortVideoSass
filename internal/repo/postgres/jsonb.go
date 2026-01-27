package postgres

import "encoding/json"

// jsonbParam converts json.RawMessage into a parameter suitable for `...::jsonb` casts.
//
// With pgx, []byte (and json.RawMessage) are encoded as bytea by default, which causes
// Postgres `::jsonb` casts to fail with `invalid input syntax for type json`.
//
// Returning nil lets SQL `coalesce($n::jsonb, '{}'::jsonb)` pick a default when desired.
func jsonbParam(raw json.RawMessage) any {
	if len(raw) == 0 {
		return nil
	}
	return string(raw)
}

func jsonbBytesParam(raw []byte) any {
	if len(raw) == 0 {
		return nil
	}
	return string(raw)
}

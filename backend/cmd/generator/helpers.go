package main

import (
	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
)

// upsertReturningID runs an INSERT ... ON CONFLICT ... RETURNING id and returns
// the resulting (new or existing) UUID.
func upsertReturningID(pg *sqlx.DB, query string, args ...interface{}) (uuid.UUID, error) {
	var id uuid.UUID
	err := pg.QueryRowx(query, args...).Scan(&id)
	return id, err
}

// nullableUUID yields a value safe for SQL: NULL when the pointer is nil.
func nullableUUID(id *uuid.UUID) interface{} {
	if id == nil {
		return nil
	}
	return *id
}

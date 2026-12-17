package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type ProcessedOperation struct {
	RequestHash string
	EntityType  string
	EntityID    string
}

func hashOperationRequest(v any) (string, error) {
	data, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), nil
}

func lookupProcessedOperation(ctx context.Context, tx pgx.Tx, userID string, operationID pgtype.UUID) (ProcessedOperation, bool, error) {
	var op ProcessedOperation
	err := tx.QueryRow(ctx, `
		SELECT request_hash, entity_type, entity_id::text
		FROM processed_operations
		WHERE user_id = $1 AND operation_id = $2
		`, userID, operationID).Scan(
		&op.RequestHash,
		&op.EntityType,
		&op.EntityID,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return ProcessedOperation{}, false, nil
	}

	if err != nil {
		return ProcessedOperation{}, false, err
	}

	return op, true, nil

}

func recordProcessedOperation(ctx context.Context, tx pgx.Tx, userID string, operationID pgtype.UUID, requestHash, entityType, entityID string) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO processed_operations (user_id, operation_id, request_hash, entity_type, entity_id)
		VALUES ($1, $2, $3, $4, $5)
	`, userID, operationID, requestHash, entityType, entityID)

	return err
}

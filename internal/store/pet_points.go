package store

import (
	"context"
	"database/sql"
	"errors"

	"github.com/liftedkilt/openchore/internal/model"
)

var ErrInsufficientPetPoints = errors.New("insufficient pet points")

// Ordinary savings toward a pet reward pause while that reward uses pet points.
const separatePetModeSQL = `EXISTS (SELECT 1 FROM app_settings WHERE key = 'family_pet_mode' AND value = 'separate')`

func (s *Store) PetMode(ctx context.Context) (string, error) {
	return petMode(ctx, s.db)
}

func petMode(ctx context.Context, q rewardQuery) (string, error) {
	var mode string
	err := q.QueryRowContext(ctx, `SELECT COALESCE(
		(SELECT value FROM app_settings WHERE key = ?),
		CASE WHEN (SELECT value FROM app_settings WHERE key = ?) = 'true' THEN ? ELSE ? END)`,
		model.SettingPetMode, model.SettingPetAchievements, model.PetModeProgress, model.PetModeClassic).Scan(&mode)
	if err != nil {
		return "", err
	}
	switch mode {
	case model.PetModeClassic, model.PetModeSeparate, model.PetModeProgress:
		return mode, nil
	default:
		return "", errors.New("invalid pet mode")
	}
}

func (s *Store) SetPetMode(ctx context.Context, mode string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `INSERT INTO app_settings(key,value) VALUES (?,?)
		ON CONFLICT(key) DO UPDATE SET value=excluded.value`, model.SettingPetMode, mode); err != nil {
		return err
	}
	if mode == model.PetModeSeparate {
		if _, err := tx.ExecContext(ctx, `INSERT INTO rewards(name,description,icon,cost,pet_action,created_by)
			SELECT 'Wash my animal', '', '🫧', 5, 'wash', id FROM users WHERE role = 'admin'
			AND NOT EXISTS (SELECT 1 FROM rewards WHERE pet_action = 'wash') ORDER BY id LIMIT 1`); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// PetPoints reads one profile's wallet and recent history from one snapshot.
// The wallet remains stored while hidden or disabled.
func (s *Store) PetPoints(ctx context.Context, userID int64) (*model.PetPointsAccount, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var visible bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM users WHERE id = ? AND role = 'child')
		AND EXISTS(SELECT 1 FROM app_settings WHERE key = 'pets_enabled' AND value = 'true')
		AND EXISTS(SELECT 1 FROM app_settings WHERE key = 'family_pet_mode' AND value = 'separate')`, userID).Scan(&visible); err != nil || !visible {
		return nil, err
	}
	account := &model.PetPointsAccount{History: []model.PetPointsEntry{}}
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(SUM(amount),0) FROM family_pet_point_entries WHERE user_id = ?`, userID).
		Scan(&account.Balance); err != nil {
		return nil, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT id, amount, reason, label, created_at FROM family_pet_point_entries
		WHERE user_id = ? ORDER BY id DESC LIMIT 50`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var entry model.PetPointsEntry
		if err := rows.Scan(&entry.ID, &entry.Amount, &entry.Reason, &entry.Label, &entry.CreatedAt); err != nil {
			return nil, err
		}
		account.History = append(account.History, entry)
	}
	return account, rows.Err()
}

// spendPetPoints checks and spends the balance in the same SQL statement and
// transaction. Neither the balance check nor the debit uses normal points.
func spendPetPoints(ctx context.Context, tx *sql.Tx, userID, redemptionID int64, cost int, label string) error {
	result, err := tx.ExecContext(ctx, `INSERT INTO family_pet_point_entries (user_id,amount,reason,redemption_id,label)
		SELECT ?, ?, 'redeem', ?, ? WHERE EXISTS (SELECT 1 FROM users WHERE id = ? AND role = 'child')
		AND (SELECT COALESCE(SUM(amount),0) FROM family_pet_point_entries WHERE user_id = ?) >= ?`, userID, -cost, redemptionID, label, userID, userID, cost)
	if err != nil {
		return err
	}
	if n, err := result.RowsAffected(); err != nil {
		return err
	} else if n == 0 {
		return ErrInsufficientPetPoints
	}
	return nil
}

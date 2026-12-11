package repository

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"id-100/internal/database"
)

var (
	// ErrSessionEnded means the bag was reset or deactivated since the request was authenticated
	ErrSessionEnded       = errors.New("bag session ended")
	ErrUploadLimitReached = errors.New("upload limit reached")
	// ErrAlreadyUploaded means the task already has an upload in this bag session
	ErrAlreadyUploaded      = errors.New("task already uploaded in this session")
	ErrContributionNotFound = errors.New("contribution not found")
	ErrContributionNotOwned = errors.New("contribution belongs to another session")
)

type UploadSession struct {
	TokenID       int
	SessionNumber int
}

type NewContribution struct {
	Session      UploadSession
	DeriveID     int
	DeriveNumber int
	ImageURL     string
	ImageLqip    string
	PlayerName   string
	PlayerCity   string
	Comment      string
}

// CreateContribution stores an upload: the contribution, its upload log and the upload slot it
// uses, all or nothing. It enforces the upload limit and one upload per task and bag session.
func CreateContribution(ctx context.Context, in NewContribution) (int, error) {
	tx, err := database.DB.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)

	// The row lock serialises concurrent uploads of one bag, so neither the limit nor the
	// one-upload-per-task rule can be raced.
	var isActive bool
	var totalSessions, totalUploads, maxUploads int
	err = tx.QueryRow(ctx,
		`SELECT COALESCE(is_active, FALSE), COALESCE(total_sessions, 0), COALESCE(total_uploads, 0), COALESCE(max_uploads, 0)
		 FROM upload_tokens WHERE id = $1 FOR UPDATE`,
		in.Session.TokenID).Scan(&isActive, &totalSessions, &totalUploads, &maxUploads)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, ErrSessionEnded
	}
	if err != nil {
		return 0, err
	}
	if !isActive || totalSessions != in.Session.SessionNumber {
		return 0, ErrSessionEnded
	}
	if totalUploads >= maxUploads {
		return 0, ErrUploadLimitReached
	}

	var alreadyUploaded bool
	err = tx.QueryRow(ctx,
		`SELECT EXISTS (
			SELECT 1 FROM upload_logs
			WHERE token_id = $1 AND session_number = $2 AND derive_number = $3 AND contribution_id IS NOT NULL
		 )`,
		in.Session.TokenID, in.Session.SessionNumber, in.DeriveNumber).Scan(&alreadyUploaded)
	if err != nil {
		return 0, err
	}
	if alreadyUploaded {
		return 0, ErrAlreadyUploaded
	}

	var contributionID int
	err = tx.QueryRow(ctx,
		`INSERT INTO contributions (derive_id, image_url, image_lqip, user_name, user_city, user_comment)
		 VALUES ($1, $2, $3, $4, $5, $6) RETURNING id`,
		in.DeriveID, in.ImageURL, in.ImageLqip, in.PlayerName, in.PlayerCity, in.Comment).Scan(&contributionID)
	if err != nil {
		return 0, err
	}

	_, err = tx.Exec(ctx,
		`INSERT INTO upload_logs (token_id, derive_number, player_name, session_number, contribution_id)
		 VALUES ($1, $2, $3, $4, $5)`,
		in.Session.TokenID, in.DeriveNumber, in.PlayerName, in.Session.SessionNumber, contributionID)
	if err != nil {
		return 0, err
	}

	_, err = tx.Exec(ctx,
		"UPDATE upload_tokens SET total_uploads = COALESCE(total_uploads, 0) + 1 WHERE id = $1",
		in.Session.TokenID)
	if err != nil {
		return 0, err
	}

	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}
	return contributionID, nil
}

// DeleteContribution removes a contribution together with its upload log and frees its upload
// slot, all or nothing. With owner set, only a contribution uploaded in that bag session is
// deleted. It returns the stored image URL so the caller can remove the file.
func DeleteContribution(ctx context.Context, contributionID int, owner *UploadSession) (string, error) {
	tx, err := database.DB.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer tx.Rollback(ctx)

	var imageURL string
	var tokenID, sessionNumber *int
	err = tx.QueryRow(ctx,
		`SELECT c.image_url, ul.token_id, ul.session_number
		 FROM contributions c
		 LEFT JOIN upload_logs ul ON ul.contribution_id = c.id
		 WHERE c.id = $1
		 FOR UPDATE OF c`,
		contributionID).Scan(&imageURL, &tokenID, &sessionNumber)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrContributionNotFound
	}
	if err != nil {
		return "", err
	}

	if owner != nil {
		if tokenID == nil || sessionNumber == nil || *tokenID != owner.TokenID || *sessionNumber != owner.SessionNumber {
			return "", ErrContributionNotOwned
		}
	}

	if _, err := tx.Exec(ctx, "DELETE FROM upload_logs WHERE contribution_id = $1", contributionID); err != nil {
		return "", err
	}
	if _, err := tx.Exec(ctx, "DELETE FROM contributions WHERE id = $1", contributionID); err != nil {
		return "", err
	}

	// total_uploads counts the uploads of the bag's current session only, so an upload from an
	// earlier session must not free a slot for the current player.
	if tokenID != nil && sessionNumber != nil {
		_, err = tx.Exec(ctx,
			`UPDATE upload_tokens SET total_uploads = total_uploads - 1
			 WHERE id = $1 AND total_sessions = $2 AND total_uploads > 0`,
			*tokenID, *sessionNumber)
		if err != nil {
			return "", err
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return "", err
	}
	return imageURL, nil
}

// RegisterPlayer registers the player of a bag session. It reports false when nothing was
// registered: the session has ended, the bag is deactivated or a player is registered already.
// The name form of one session can be open on several devices, and only the first one counts.
func RegisterPlayer(ctx context.Context, session UploadSession, playerName, playerCity string) (bool, error) {
	result, err := database.DB.Exec(ctx,
		`UPDATE upload_tokens
		 SET current_player = $1, current_player_city = $2, session_started_at = NOW()
		 WHERE id = $3 AND total_sessions = $4 AND is_active AND COALESCE(current_player, '') = ''`,
		playerName, playerCity, session.TokenID, session.SessionNumber)
	if err != nil {
		return false, err
	}
	return result.RowsAffected() == 1, nil
}

// EndSession ends a bag session: the bag is emptied for the next player and the cookies of the
// session stop working. It reports false when the session is not the bag's current one any more
// or the bag is deactivated; a deactivated bag is only brought back by an admin.
func EndSession(ctx context.Context, session UploadSession) (bool, error) {
	result, err := database.DB.Exec(ctx,
		`UPDATE upload_tokens
		 SET total_uploads = 0, total_sessions = total_sessions + 1, session_started_at = NOW(),
		     current_player = NULL, current_player_city = NULL
		 WHERE id = $1 AND total_sessions = $2 AND is_active`,
		session.TokenID, session.SessionNumber)
	if err != nil {
		return false, err
	}
	return result.RowsAffected() == 1, nil
}

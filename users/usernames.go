package users

import (
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	. "litloop/backend/internal/httpapi"
	"litloop/backend/internal/models"

	"gorm.io/gorm"
)

// The username admin is the superuser flag with a fallback to the drip
// account, so the panel works even if flags were never granted.
func (handler *Handler) requireUsernameAdmin(req *Request) {
	if req.User == nil {
		Fail(401, "Authentication required")
	}
	if req.User.IsSuperuser {
		return
	}
	if req.User.Username == "drip" {
		return
	}
	Fail(403, "Forbidden")
}

func validReservedUsername(raw string) (string, bool) {
	username := strings.TrimSpace(raw)
	if username == "" || len(username) > 64 {
		return "", false
	}
	return username, true
}

// Account creation, username changes and reservations share the same lock
// because their unique indexes cover two different tables.
func lockUsernames(tx *gorm.DB) error {
	if tx.Dialector.Name() == "postgres" {
		return tx.Exec("SELECT pg_advisory_xact_lock(hashtext('litloop.usernames'))").Error
	}
	return nil
}

func usernameTaken(tx *gorm.DB, username string, exceptUserID int64) bool {
	var count int64
	Check(tx.Model(&models.User{}).Where("username = ? AND id <> ?", username, exceptUserID).Count(&count).Error)
	return count > 0
}

func usernameReserved(tx *gorm.DB, username string, exceptUserID int64) bool {
	var count int64
	Check(tx.Model(&models.ReservedUsername{}).
		Where("username = ? AND (assigned_to_id IS NULL OR assigned_to_id <> ?)", username, exceptUserID).
		Count(&count).Error)
	return count > 0
}

func availableUsername(tx *gorm.DB, requested string) string {
	username := requested
	for usernameTaken(tx, username, 0) || usernameReserved(tx, username, 0) {
		const suffixLength = 8
		for len(requested) > 255-1-suffixLength {
			_, size := utf8.DecodeLastRuneInString(requested)
			requested = requested[:len(requested)-size]
		}
		username = requested + "_" + Token()[:suffixLength]
	}
	return username
}

func (handler *Handler) reservedUsernameJSON(entry models.ReservedUsername) map[string]any {
	out := map[string]any{"id": entry.ID, "username": entry.Username, "assigned_to": nil, "reserved_by": nil}
	if entry.AssignedToID != nil {
		var user models.User
		if handler.DB.First(&user, *entry.AssignedToID).Error == nil {
			out["assigned_to"] = map[string]any{"id": user.ID, "username": user.Username}
		}
	}
	if entry.ReservedByID != nil {
		var user models.User
		if handler.DB.First(&user, *entry.ReservedByID).Error == nil {
			out["reserved_by"] = map[string]any{"id": user.ID, "username": user.Username}
		}
	}
	return out
}

// ReservedUsernames lists every reserved username with its assignee.
func (handler *Handler) ReservedUsernames(req *Request) any {
	handler.requireUsernameAdmin(req)
	entries := All[models.ReservedUsername](handler.DB.Order("username ASC"))
	out := make([]any, 0, len(entries))
	for _, entry := range entries {
		out = append(out, handler.reservedUsernameJSON(entry))
	}
	return map[string]any{"usernames": out}
}

// ReserveUsernames holds handles and optionally assigns them to an existing user.
// An existing unassigned reservation can be assigned by submitting its name again.
func (handler *Handler) ReserveUsernames(req *Request) any {
	handler.requireUsernameAdmin(req)
	body := req.Body()
	var raw []string
	switch value := body["usernames"].(type) {
	case string:
		raw = strings.FieldsFunc(value, func(ch rune) bool { return ch == ',' || ch == '\n' || ch == ';' })
	case []any:
		for _, item := range value {
			raw = append(raw, Str(item))
		}
	default:
		Fail(400, "usernames is required")
	}
	assignee := strings.TrimSpace(Str(body["assign_to"]))
	saved := []models.ReservedUsername{}
	skipped := []any{}
	skip := func(username, reason string) {
		skipped = append(skipped, map[string]any{"username": username, "reason": reason})
	}
	req.Tx(func(tx *gorm.DB) error {
		if err := lockUsernames(tx); err != nil {
			return err
		}
		var targetID *int64
		if assignee != "" {
			var target models.User
			err := tx.Where("username = ?", assignee).First(&target).Error
			if errors.Is(err, gorm.ErrRecordNotFound) {
				Fail(404, fmt.Sprintf("User %s not found", assignee))
			}
			if err != nil {
				return err
			}
			targetID = Ptr(target.ID)
		}
		seen := map[string]bool{}
		for _, name := range raw {
			username, ok := validReservedUsername(name)
			if !ok {
				skip(strings.TrimSpace(name), "invalid username")
				continue
			}
			if seen[username] {
				skip(username, "duplicate")
				continue
			}
			seen[username] = true
			if usernameTaken(tx, username, 0) {
				reason := "taken"
				if username == assignee {
					reason = "already owned by assignee"
				}
				skip(username, reason)
				continue
			}

			entry := models.ReservedUsername{Username: username, AssignedToID: targetID, ReservedByID: Ptr(req.User.ID)}
			var existing models.ReservedUsername
			switch err := tx.Where("username = ?", username).First(&existing).Error; {
			case errors.Is(err, gorm.ErrRecordNotFound):
				if err := tx.Create(&entry).Error; err != nil {
					return err
				}
			case err != nil:
				return err
			case existing.AssignedToID != nil || targetID == nil:
				skip(username, "already reserved")
				continue
			default:
				if err := tx.Model(&existing).Update("assigned_to_id", targetID).Error; err != nil {
					return err
				}
				existing.AssignedToID = targetID
				entry = existing
			}
			saved = append(saved, entry)
		}
		return nil
	})
	reserved := make([]any, 0, len(saved))
	for _, entry := range saved {
		reserved = append(reserved, handler.reservedUsernameJSON(entry))
	}
	return map[string]any{"reserved": reserved, "skipped": skipped}
}

// ReleaseUsername frees one reserved handle.
func (handler *Handler) ReleaseUsername(req *Request) any {
	handler.requireUsernameAdmin(req)
	username := strings.TrimSpace(req.Param("username"))
	if username == "" {
		Fail(400, "username is required")
	}
	req.Tx(func(tx *gorm.DB) error {
		if err := lockUsernames(tx); err != nil {
			return err
		}
		deleted := tx.Where("username = ?", username).Delete(&models.ReservedUsername{})
		if deleted.Error == nil && deleted.RowsAffected == 0 {
			Fail(404, "Not reserved")
		}
		return deleted.Error
	})
	return map[string]any{"status": "released"}
}

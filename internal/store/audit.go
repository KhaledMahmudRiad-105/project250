package store

type AuditEntry struct {
	ID        int64
	Username  string
	Action    string
	Entity    string
	EntityID  int64
	Details   string
	CreatedAt string
}

// AddAudit records one change. userID 0 means "system".
func (s *Store) AddAudit(userID int64, username, action, entity string, entityID int64, details string) error {
	if username == "" {
		username = "system"
	}
	_, err := s.DB.Exec(`
		INSERT INTO audit_log (user_id, username, action, entity, entity_id, details)
		VALUES (?, ?, ?, ?, ?, ?)`,
		nullInt(userID), username, action, entity, nullInt(entityID), details)
	return err
}

// ListAudit returns one page of the log, newest first, optionally filtered by text.
func (s *Store) ListAudit(query string, pageNumber, perPage int) ([]AuditEntry, Page, error) {
	where := " WHERE ? = '' OR username LIKE ? OR entity LIKE ? OR action LIKE ? OR details LIKE ?"
	args := []any{query, like(query), like(query), like(query), like(query)}
	page := Page{Number: max(pageNumber, 1), PerPage: perPage}
	total, err := s.count("SELECT COUNT(*) FROM audit_log"+where, args...)
	if err != nil {
		return nil, page, err
	}
	page.Total = total
	rows, err := s.DB.Query(`
		SELECT id, username, action, entity, COALESCE(entity_id, 0), details, created_at
		FROM audit_log`+where+` ORDER BY id DESC LIMIT ? OFFSET ?`,
		append(args, page.PerPage, page.Offset())...)
	list, err := collect(rows, err, func(r scanner) (AuditEntry, error) {
		var e AuditEntry
		err := r.Scan(&e.ID, &e.Username, &e.Action, &e.Entity, &e.EntityID, &e.Details, &e.CreatedAt)
		return e, err
	})
	return list, page, err
}

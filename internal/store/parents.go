package store

// ParentsWithoutAccount lists parents who cannot log in yet.
func (s *Store) ParentsWithoutAccount() ([]Option, error) {
	return s.options(`SELECT id, name FROM parents
		WHERE id NOT IN (SELECT parent_id FROM users WHERE parent_id IS NOT NULL) ORDER BY name`)
}

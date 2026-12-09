package auth

func NotHidden(viewer, other string) string {
	return "(NOT EXISTS (SELECT 1 FROM blocked_pairs b WHERE b.user_id = " + viewer + " AND b.other_id = " + other + ")" +
		" AND NOT EXISTS (SELECT 1 FROM banned_users x WHERE x.id = " + other + "))"
}

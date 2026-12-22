package store

import "context"

func (s *Store) ParticipatesOn(ctx context.Context, user int64, date string) (bool, error) {
	active, err := participationDates(ctx, s.db, user, []string{date})
	return len(active) != 0, err
}

func participationDates(ctx context.Context, db FamilyTaskDB, user int64, dates []string) ([]string, error) {
	rows, err := db.QueryContext(ctx, `SELECT start_day,COALESCE(end_day,'9999-12-31')
		FROM family_participation_breaks WHERE user_id=?`, user)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var breaks [][2]string
	for rows.Next() {
		var span [2]string
		if err := rows.Scan(&span[0], &span[1]); err != nil {
			return nil, err
		}
		breaks = append(breaks, span)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(breaks) == 0 {
		return dates, nil
	}
	var active []string
	for _, day := range dates {
		blocked := false
		for _, span := range breaks {
			if span[0] <= day && day < span[1] {
				blocked = true
				break
			}
		}
		if !blocked {
			active = append(active, day)
		}
	}
	return active, nil
}

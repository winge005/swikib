package persistencelocal

type CategoryCount struct {
	Name  string
	Count int
}

func GetCategoryCounts() ([]CategoryCount, error) {
	var counts []CategoryCount

	rows, err := db.Query("select category, count(*) from pages group by category order by category collate nocase")
	if err != nil {
		return counts, err
	}
	defer rows.Close()

	for rows.Next() {
		var name string
		var count int
		if err := rows.Scan(&name, &count); err != nil {
			return counts, err
		}
		counts = append(counts, CategoryCount{Name: name, Count: count})
	}

	if err := rows.Err(); err != nil {
		return counts, err
	}

	return counts, nil
}

package training

import "time"

type Schedule struct {
	Days   int32
	Streak int32
	Due    time.Time
}

// A lapse gets a same-session retry. Assisted solves get a short interval.
// Extra practice before a scheduled recall cannot inflate mastery or push a
// successful review farther away. A lapse can always bring it forward.
func Next(now time.Time, previous Schedule, rating string) Schedule {
	switch rating {
	case "again":
		return Schedule{Due: now.Add(10 * time.Minute)}
	case "hard":
		return Schedule{Days: 1, Due: now.AddDate(0, 0, 1)}
	case "good", "easy":
		if previous.Due.After(now) {
			return previous
		}
		if previous.Streak == 0 {
			previous.Days = 0
		}
		days := max(int32(2), (previous.Days*5+1)/2)
		if rating == "easy" {
			days = max(int32(4), previous.Days*3)
		}
		days = min(days, 90)
		return Schedule{Days: days, Streak: previous.Streak + 1, Due: now.AddDate(0, 0, int(days))}
	default:
		return previous
	}
}

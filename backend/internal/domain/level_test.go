package domain

import "testing"

func TestLevelProgress(t *testing.T) {
	for _, tc := range []struct{ xp, level, progress, cost int }{
		{-10, 1, 0, 200}, {0, 1, 0, 200}, {199, 1, 199, 200}, {200, 2, 0, 300},
		{499, 2, 299, 300}, {500, 3, 0, 400}, {899, 3, 399, 400}, {900, 4, 0, 500},
		{1400, 5, 0, 600}, {4399, 8, 899, 900}, {4400, 9, 0, 1000},
		{5399, 9, 999, 1000}, {5400, 10, 0, 1000}, {6400, 11, 0, 1000}, {1000000, 1004, 600, 1000},
	} {
		level, progress, cost := LevelProgress(tc.xp)
		if level != tc.level || progress != tc.progress || cost != tc.cost {
			t.Errorf("XP=%d: got (%d,%d,%d), want (%d,%d,%d)", tc.xp, level, progress, cost, tc.level, tc.progress, tc.cost)
		}
	}
}

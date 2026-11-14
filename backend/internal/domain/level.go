package domain

// LevelProgress increases the cost of each level from 200 to 1000 XP.
// At the cap every subsequent level costs 1000 XP.
func LevelProgress(totalXP int) (level, xpInLevel, xpForNextLevel int) {
	if totalXP < 0 {
		totalXP = 0
	}
	level, xpForNextLevel = 1, 200
	for xpForNextLevel < 1000 && totalXP >= xpForNextLevel {
		totalXP -= xpForNextLevel
		level++
		xpForNextLevel += 100
	}
	if xpForNextLevel == 1000 {
		level += totalXP / 1000
		totalXP %= 1000
	}
	return level, totalXP, xpForNextLevel
}

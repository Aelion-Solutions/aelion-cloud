package jobs

// MapPriority converts the TS 0-10 priority scale (higher = more urgent,
// default 0 - see queue.ts's `options.priority ?? 0`) onto River's
// 1(highest)-4(lowest) scale. The mapping is intentionally coarse: River
// only has 4 priority buckets, so several TS priority values collapse onto
// the same bucket.
func MapPriority(tsPriority int) int {
	switch {
	case tsPriority < 0:
		tsPriority = 0
	case tsPriority > 10:
		tsPriority = 10
	}
	riverPriority := 4 - (tsPriority*3)/10
	switch {
	case riverPriority < 1:
		return 1
	case riverPriority > 4:
		return 4
	default:
		return riverPriority
	}
}

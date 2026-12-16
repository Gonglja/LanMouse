package protocol

import "math"

// CeilPositive returns ceil(value / divisor) for positive values, or zero.
func CeilPositive(value, divisor int64) int64 {
	if value <= 0 || divisor <= 0 {
		return 0
	}
	return int64(math.Ceil(float64(value) / float64(divisor)))
}

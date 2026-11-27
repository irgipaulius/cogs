package store

import "strings"

const base32 = "0123456789bcdefghjkmnpqrstuvwxyz"

func geohash(lat, lng float64, prec int) string {
	var minLat, maxLat = -90.0, 90.0
	var minLng, maxLng = -180.0, 180.0
	var b strings.Builder
	even := true
	bit := 0
	ch := 0
	for b.Len() < prec {
		if even {
			mid := (minLng + maxLng) / 2
			if lng >= mid {
				ch |= 1 << (4 - bit)
				minLng = mid
			} else {
				maxLng = mid
			}
		} else {
			mid := (minLat + maxLat) / 2
			if lat >= mid {
				ch |= 1 << (4 - bit)
				minLat = mid
			} else {
				maxLat = mid
			}
		}
		even = !even
		if bit < 4 {
			bit++
			continue
		}
		b.WriteByte(base32[ch])
		bit = 0
		ch = 0
	}
	return b.String()
}

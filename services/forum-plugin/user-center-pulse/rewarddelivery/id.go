// Package rewarddelivery partitions receipt IDs for the shared reward pipeline.
package rewarddelivery

import (
	"crypto/sha256"
	"encoding/binary"
)

// AwardBase separates content awards from limited-gift round IDs. Both ranges
// fit in signed 64-bit SQL and are transported as exact integers on the server.
const AwardBase = 1 << 62

// NewYear2027 is reserved between ordinary auto-increment rounds and the
// hashed awards namespace. Every retry uses this exact round and recipient.
const NewYear2027 uint64 = (1 << 61) + 20270101

// Greeting2027 is independent of the one-day roster, even for the same member.
const Greeting2027 uint64 = (1 << 61) + 20270107

func AwardID(source string) uint64 {
	sum := sha256.Sum256([]byte("metar-content-award-v1:" + source))
	return AwardBase | (binary.BigEndian.Uint64(sum[:8]) & (AwardBase - 1))
}

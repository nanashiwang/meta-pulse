package ports

// NewYear2027Round is the stable forum receipt namespace for this event.
const NewYear2027Round uint64 = (1 << 61) + 20270101

// Greeting2027Round is the separate full-community week. Only its published
// fixed amount is eligible; it never shares the sealed packet's allowance.
const Greeting2027Round uint64 = (1 << 61) + 20270107
const Greeting2027Cents int64 = 2027

// NewYearMaxPacketCents bounds one frozen packet: 11,688 for spend plus 2,500 for contribution.
const NewYearMaxPacketCents int64 = 14_188

type GiftOrder struct {
	Round   uint64 `json:"round"`
	Forum   uint64 `json:"forum"`
	Actor   uint64 `json:"actor"`
	Flash   int64  `json:"flash"`
	Tickets int64  `json:"tickets"`
}

// ValidPrizes applies the same bounds on import and recovery. A New Year
// packet is flash-only; ordinary gifts may also contain or consist of tickets.
func (o GiftOrder) ValidPrizes() bool {
	if o.Round == Greeting2027Round {
		return o.Flash == Greeting2027Cents && o.Tickets == 0
	}
	if o.Round == NewYear2027Round {
		return o.Flash > 0 && o.Flash <= NewYearMaxPacketCents && o.Tickets == 0
	}
	return o.Flash >= 0 && o.Flash <= 1_000_000 && o.Tickets >= 0 && o.Tickets <= 100 &&
		(o.Flash > 0 || o.Tickets > 0)
}

// ValidOrder is for complete persisted entries, not amount-only verification.
func (o GiftOrder) ValidOrder() bool {
	return o.Round != 0 && o.Forum != 0 && o.Actor != 0 && o.ValidPrizes() &&
		(o.Round != Greeting2027Round || o.Actor == o.Forum)
}

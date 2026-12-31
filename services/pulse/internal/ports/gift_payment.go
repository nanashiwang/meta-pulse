package ports

// GiftPayment is the internal read model, never a browser response.
type GiftPayment struct {
	Flash         bool   `json:"flash_paid"`
	Tickets       int64  `json:"tickets"`
	PacketReceipt string `json:"packet_receipt,omitempty"`
}

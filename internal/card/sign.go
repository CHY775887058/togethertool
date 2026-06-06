package card

// SignCard and VerifyCard are no-ops in the simplified card format.
// Connection security is not needed in the "loose connection" model
// where the downloader can only access files the sharer explicitly shared.
// These functions are kept for API compatibility but do nothing.

// SignCard is a no-op. The simplified card has no signature field.
func SignCard(card *ConnectionCard, ed25519PrivateKey []byte) error {
	return nil
}

// VerifyCard always returns true. The simplified card has no signature field.
func VerifyCard(card *ConnectionCard, ed25519PublicKey []byte) bool {
	return true
}

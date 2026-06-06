package card

import (
	"errors"
	"fmt"
	"math/big"
	"strings"

	"github.com/klauspost/compress/zstd"
)

const bitcoinAlphabet = "123456789ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz"

// base58Encode encodes a byte slice to a Base58 string using the Bitcoin alphabet.
func base58Encode(data []byte) string {
	if len(data) == 0 {
		return ""
	}

	// Convert byte slice to big integer.
	x := new(big.Int).SetBytes(data)

	// Encode using base58.
	base := big.NewInt(58)
	zero := big.NewInt(0)
	mod := new(big.Int)

	var result []byte
	for x.Cmp(zero) > 0 {
		x.DivMod(x, base, mod)
		result = append(result, bitcoinAlphabet[mod.Int64()])
	}

	// Leading zero bytes become '1' in base58.
	for _, b := range data {
		if b != 0 {
			break
		}
		result = append(result, '1')
	}

	// Reverse the result.
	for i, j := 0, len(result)-1; i < j; i, j = i+1, j-1 {
		result[i], result[j] = result[j], result[i]
	}

	return string(result)
}

// base58Decode decodes a Base58 string using the Bitcoin alphabet.
func base58Decode(s string) ([]byte, error) {
	if len(s) == 0 {
		return nil, errors.New("empty base58 string")
	}

	// Build decode lookup table.
	decodeMap := make(map[byte]int, 58)
	for i := 0; i < len(bitcoinAlphabet); i++ {
		decodeMap[bitcoinAlphabet[i]] = i
	}

	// Count leading '1's (leading zero bytes).
	leadingZeros := 0
	for _, ch := range s {
		if ch != '1' {
			break
		}
		leadingZeros++
	}

	// Convert base58 string to big integer.
	x := big.NewInt(0)
	base := big.NewInt(58)

	for _, ch := range s {
		idx, ok := decodeMap[byte(ch)]
		if !ok {
			return nil, fmt.Errorf("invalid base58 character: %c", ch)
		}
		x.Mul(x, base)
		x.Add(x, big.NewInt(int64(idx)))
	}

	// Convert big integer to bytes.
	decoded := x.Bytes()

	// Prepend leading zero bytes.
	result := make([]byte, leadingZeros+len(decoded))
	copy(result[leadingZeros:], decoded)

	return result, nil
}

// formatWithDashes inserts a dash every 5 characters for readability.
func formatWithDashes(s string) string {
	if len(s) <= 5 {
		return s
	}
	var b strings.Builder
	for i, ch := range s {
		if i > 0 && i%5 == 0 {
			b.WriteByte('-')
		}
		b.WriteRune(ch)
	}
	return b.String()
}

// stripDashes removes all dash characters from the string.
func stripDashes(s string) string {
	return strings.ReplaceAll(s, "-", "")
}

// EncodeCard serializes the ConnectionCard, compresses it with Zstd (level 3),
// and encodes it as a Base58 string with dashes every 5 characters.
func EncodeCard(card *ConnectionCard) (string, error) {
	data, err := card.MarshalBinary()
	if err != nil {
		return "", fmt.Errorf("marshal card: %w", err)
	}

	// Compress with Zstd level 3.
	var compressed []byte
	encoder, err := zstd.NewWriter(nil, zstd.WithEncoderLevel(zstd.EncoderLevel(3)))
	if err != nil {
		return "", fmt.Errorf("create zstd encoder: %w", err)
	}
	compressed = encoder.EncodeAll(data, nil)
	encoder.Close()

	// Base58 encode.
	encoded := base58Encode(compressed)

	// Format with dashes.
	return formatWithDashes(encoded), nil
}

// DecodeCard reverses the EncodeCard process: strips dashes, Base58 decodes,
// Zstd decompresses, and unmarshals into a ConnectionCard.
func DecodeCard(encoded string) (*ConnectionCard, error) {
	// Strip dashes.
	clean := stripDashes(encoded)

	// Base58 decode.
	compressed, err := base58Decode(clean)
	if err != nil {
		return nil, fmt.Errorf("base58 decode: %w", err)
	}

	// Zstd decompress.
	decoder, err := zstd.NewReader(nil)
	if err != nil {
		return nil, fmt.Errorf("create zstd decoder: %w", err)
	}
	data, err := decoder.DecodeAll(compressed, nil)
	decoder.Close()
	if err != nil {
		return nil, fmt.Errorf("zstd decompress: %w", err)
	}

	// Unmarshal.
	var card ConnectionCard
	if err := card.UnmarshalBinary(data); err != nil {
		return nil, fmt.Errorf("unmarshal card: %w", err)
	}

	return &card, nil
}

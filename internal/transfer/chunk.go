package transfer

import (
	"encoding/base64"
	"hash/crc32"
	"io"
	"os"
)

const DefaultChunkSize int32 = 65536 // 64KB

// ChunkData represents a single chunk of file data being transferred.
type ChunkData struct {
	TransferID string `json:"transfer_id"`
	FileIndex  int32  `json:"file_index"`
	ChunkIndex int32  `json:"chunk_index"`
	Data       string `json:"data"`  // base64 encoded in JSON
	CRC32      uint32 `json:"crc32"`
}

// ChunkAck acknowledges receipt of chunks.
type ChunkAck struct {
	TransferID    string `json:"transfer_id"`
	FileIndex     int32  `json:"file_index"`
	LastChunk     int32  `json:"last_chunk"`
	ReceivedCount int32  `json:"received_count"`
}

// ComputeCRC32 computes the CRC32 checksum of the given data.
func ComputeCRC32(data []byte) uint32 {
	return crc32.ChecksumIEEE(data)
}

// ReadChunk reads a specific chunk from the file.
func ReadChunk(file *os.File, chunkIndex int32, chunkSize int32) ([]byte, error) {
	offset := int64(chunkIndex) * int64(chunkSize)
	buf := make([]byte, chunkSize)

	n, err := file.ReadAt(buf, offset)
	if err != nil && err != io.EOF {
		return nil, err
	}

	return buf[:n], nil
}

// EncodeChunkData creates a ChunkData with base64-encoded payload.
func EncodeChunkData(transferID string, fileIndex int32, chunkIndex int32, rawData []byte) *ChunkData {
	return &ChunkData{
		TransferID: transferID,
		FileIndex:  fileIndex,
		ChunkIndex: chunkIndex,
		Data:       base64.StdEncoding.EncodeToString(rawData),
		CRC32:      ComputeCRC32(rawData),
	}
}

// DecodeData decodes the base64-encoded data from a ChunkData.
func (c *ChunkData) DecodeData() ([]byte, error) {
	return base64.StdEncoding.DecodeString(c.Data)
}

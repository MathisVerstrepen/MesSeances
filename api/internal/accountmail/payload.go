package accountmail

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"io"
)

// maxMessageBytes bounds the JSON form of a message, and so its HTML part.
// Gmail clips a message above about 102 KB, which would hide its footer.
const maxMessageBytes = 100 * 1024

var ErrMessageTooLarge = errors.New("account mail message too large")

// EncodeMessage returns the outbox plaintext of a message: JSON when it fits in
// one encrypted payload, gzipped JSON otherwise. Digests repeat the same markup
// for each entry, so they compress well.
func EncodeMessage(message Message) ([]byte, error) {
	plain, err := json.Marshal(message)
	if err != nil {
		return nil, err
	}
	if len(plain) <= MaxPayloadBytes {
		return plain, nil
	}
	if len(plain) > maxMessageBytes {
		return nil, ErrMessageTooLarge
	}
	var packed bytes.Buffer
	writer := gzip.NewWriter(&packed)
	if _, err := writer.Write(plain); err != nil {
		return nil, err
	}
	if err := writer.Close(); err != nil {
		return nil, err
	}
	if packed.Len() > MaxPayloadBytes {
		return nil, ErrMessageTooLarge
	}
	return packed.Bytes(), nil
}

// DecodeMessage reads both forms. A JSON object never starts with the gzip
// header.
func DecodeMessage(payload []byte) (Message, error) {
	var message Message
	if bytes.HasPrefix(payload, []byte{0x1f, 0x8b}) {
		reader, err := gzip.NewReader(bytes.NewReader(payload))
		if err != nil {
			return message, ErrPayload
		}
		payload, err = io.ReadAll(io.LimitReader(reader, maxMessageBytes+1))
		if err != nil || len(payload) > maxMessageBytes {
			return message, ErrPayload
		}
	}
	if err := json.Unmarshal(payload, &message); err != nil {
		return Message{}, ErrPayload
	}
	return message, nil
}

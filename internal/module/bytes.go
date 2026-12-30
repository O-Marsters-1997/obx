package module

import (
	"encoding/base64"
	"encoding/hex"
)

func ArrayBufferToBase64(buffer []byte) string {
	return base64.StdEncoding.EncodeToString(buffer)
}

func ArrayBufferToHex(data []byte) string {
	return hex.EncodeToString(data)
}

func Base64ToArrayBuffer(s string) []byte {
	out, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		return nil
	}
	return out
}

func HexToArrayBuffer(s string) []byte {
	out, err := hex.DecodeString(s)
	if err != nil {
		return nil
	}
	return out
}

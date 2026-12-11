package userkey

import (
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"encoding/hex"
	"errors"
)

// EncryptHex applies the mini-program's AES-CBC and PKCS#7 encoding.
func (m Material) EncryptHex(raw []byte) (string, error) {
	key, err := base64.StdEncoding.DecodeString(m.Key)
	if err != nil {
		return "", errors.New("加密密钥无效")
	}
	block, err := aes.NewCipher(key)
	if err != nil || len(m.IV) != aes.BlockSize {
		return "", errors.New("加密参数无效")
	}
	padding := aes.BlockSize - len(raw)%aes.BlockSize
	encrypted := make([]byte, len(raw)+padding)
	copy(encrypted, raw)
	for i := len(raw); i < len(encrypted); i++ {
		encrypted[i] = byte(padding)
	}
	cipher.NewCBCEncrypter(block, []byte(m.IV)).CryptBlocks(encrypted, encrypted)
	return hex.EncodeToString(encrypted), nil
}

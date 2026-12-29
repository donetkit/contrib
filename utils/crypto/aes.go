package crypto

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"encoding/hex"
	"errors"
)

// PKCS7 填充模式
func pKCS7Padding(data []byte, blockSize int) []byte {
	padding := blockSize - len(data)%blockSize
	latest := bytes.Repeat([]byte{byte(padding)}, padding)
	return append(data, latest...)
}

// 填充的反向操作，删除填充字符串
func pKCS7UnPadding(data []byte) ([]byte, error) {
	length := len(data)
	if length == 0 {
		return nil, errors.New("data is empty")
	} else {
		padding := int(data[length-1])
		if padding < 1 || padding > aes.BlockSize || padding > length || !bytes.Equal(data[length-padding:], bytes.Repeat([]byte{byte(padding)}, padding)) {
			return nil, errors.New("invalid ciphertext")
		}
		return data[:length-padding], nil
	}
}

// aesEncrypt 加密
func aesEncrypt(data []byte, key []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	blockSize := block.BlockSize()
	data = pKCS7Padding(data, blockSize)
	blocMode := cipher.NewCBCEncrypter(block, key[:blockSize])
	encrypted := make([]byte, len(data))
	blocMode.CryptBlocks(encrypted, data)
	return encrypted, nil
}

// aesDeCrypt 实现解密
func aesDeCrypt(data []byte, key []byte) (string, error) {
	//创建加密算法实例
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	blockSize := block.BlockSize()
	if len(data) == 0 || len(data)%blockSize != 0 {
		return "", errors.New("invalid ciphertext")
	}
	blockMode := cipher.NewCBCDecrypter(block, key[:blockSize])
	origData := make([]byte, len(data))
	blockMode.CryptBlocks(origData, data)
	origData, err = pKCS7UnPadding(origData)
	if err != nil {
		return "", err
	}
	return string(origData), err
}

// EnCrypt encodes legacy CBC data.
// Deprecated: use EncryptGCM for new data.
func EnCrypt(str, key string) (string, error) {
	result, err := aesEncrypt([]byte(str), []byte(key))
	if err != nil {
		return "", err
	}
	return hex.EncodeToString(result), nil
}

// DeCrypt decodes legacy CBC data.
// Deprecated: use DecryptGCM for new data.
func DeCrypt(str, key string) (string, error) {
	temp, err := hex.DecodeString(str)
	if err != nil {
		return "", err
	}
	res, err := aesDeCrypt(temp, []byte(key))
	if err != nil {
		return "", err
	}
	return res, nil
}

// EncryptGCM returns a hex-encoded authenticated message with a random nonce.
// Use a separate AES key for this format.
func EncryptGCM(plaintext, key string) (string, error) {
	aead, err := newGCM(key)
	if err != nil {
		return "", err
	}
	return hex.EncodeToString(aead.Seal(nil, nil, []byte(plaintext), nil)), nil
}

// DecryptGCM accepts only authenticated GCM messages.
func DecryptGCM(encoded, key string) (string, error) {
	aead, err := newGCM(key)
	if err != nil {
		return "", err
	}
	data, err := hex.DecodeString(encoded)
	if err != nil {
		return "", err
	}
	plaintext, err := aead.Open(nil, nil, data, nil)
	if err != nil {
		return "", err
	}
	return string(plaintext), nil
}

func newGCM(key string) (cipher.AEAD, error) {
	block, err := aes.NewCipher([]byte(key))
	if err != nil {
		return nil, err
	}
	return cipher.NewGCMWithRandomNonce(block)
}

package crypto

import (
	"crypto/rsa"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"math/big"
	"math/bits"
)

func swapByte32(v uint32) uint32 {
	return bits.ReverseBytes32(v)
}

func RSAPrivateEncrypt(key *rsa.PrivateKey, data []byte) ([]byte, error) {
	// Raw RSA (no padding): data^d mod n
	k := key.Size()

	c := new(big.Int).SetBytes(data)
	m := new(big.Int).Exp(c, key.D, key.N)

	result := make([]byte, k)
	m.FillBytes(result)
	return result, nil
}

func GetLoginKey(uid uint32, key *rsa.PrivateKey) (string, error) {
	swapped := swapByte32(uid)

	// Token layout: 4-byte swapped UID, a 32-byte NUL-padded decimal UID,
	// a 4-byte fixed magic value, and a 6-byte suffix (46 bytes total).
	token := make([]byte, 46)

	// bytes 0-3: swapped UID
	binary.LittleEndian.PutUint32(token[0:4], swapped)

	// bytes 4-35: decimal UID, NUL padded (the original writes zeros here, not 0x01)
	uidStr := fmt.Sprintf("%d", uid)
	copy(token[4:], []byte(uidStr))
	// rest of bytes 4-35 already zero from make()

	// bytes 36-39: fixed magic {0x55, 0x91, 0x45, 0x10}
	token[36] = 0x55
	token[37] = 0x91
	token[38] = 0x45
	token[39] = 0x10

	// bytes 40-45: fixed suffix {0x01, 0x04, 0x03, 0x03, 0x01, 0x01}
	token[40] = 0x01
	token[41] = 0x04
	token[42] = 0x03
	token[43] = 0x03
	token[44] = 0x01
	token[45] = 0x01

	// Raw RSA private-key operation (no padding), same as the original
	// RSA_private_encrypt(..., RSA_NO_PADDING) call in the LoginKey path.
	encrypted, err := RSAPrivateEncrypt(key, token)
	if err != nil {
		return "", err
	}

	return base64.StdEncoding.EncodeToString(encrypted), nil
}

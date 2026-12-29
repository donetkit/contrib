package crypto

import "testing"

func TestEncryptionRoundTrip(t *testing.T) {
	for _, plain := range []string{"", "缓存内容", "1234567890abcdef"} {
		const key = "1234567890abcdef"
		legacy, err := EnCrypt(plain, key)
		if err != nil {
			t.Fatal(err)
		}
		if got, err := DeCrypt(legacy, key); err != nil || got != plain {
			t.Fatal(got, err)
		}
		const newKey = "abcdefghijklmnop"
		msg, err := EncryptGCM(plain, newKey)
		if err != nil {
			t.Fatal(err)
		}
		if got, err := DecryptGCM(msg, newKey); err != nil || got != plain {
			t.Fatal(got, err)
		}
	}
}

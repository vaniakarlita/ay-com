package crypto

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestEncryptDecryptRoundTrip(t *testing.T) {
	key := "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	nik := "3174012345678901"

	enc1, err := Encrypt(nik, key)
	require.NoError(t, err)
	require.NotEqual(t, nik, enc1)

	enc2, err := Encrypt(nik, key)
	require.NoError(t, err)
	require.NotEqual(t, enc1, enc2)

	dec, err := Decrypt(enc1, key)
	require.NoError(t, err)
	require.Equal(t, nik, dec)
}

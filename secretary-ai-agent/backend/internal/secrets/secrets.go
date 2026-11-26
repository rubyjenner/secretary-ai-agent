// Package secrets will encrypt/decrypt LINE channel secrets and access tokens
// before they touch the database (AES-GCM with SECRET_KEY).
//
// TODO: implement. For the skeleton these are pass-through so the flow can be
// exercised locally. Do NOT ship this to a real environment.
package secrets

func Encrypt(plain string) (string, error)  { return plain, nil }
func Decrypt(stored string) (string, error) { return stored, nil }

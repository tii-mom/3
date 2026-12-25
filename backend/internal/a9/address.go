// Package a9 contains the TON/A9 protocol primitives reused by 3API.
// The address and ton_proof checks mirror the A9 project's wallet login rules.
package a9

import (
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

var rawAddressPattern = regexp.MustCompile(`^(-?\d{1,3}):([0-9a-fA-F]{64})$`)

// Address is a parsed TON address. Only standard workchains are accepted.
type Address struct {
	Workchain int
	Hash      [32]byte
}

func crc16(data []byte) uint16 {
	var crc uint16
	for _, b := range data {
		crc ^= uint16(b) << 8
		for i := 0; i < 8; i++ {
			if crc&0x8000 != 0 {
				crc = (crc << 1) ^ 0x1021
			} else {
				crc <<= 1
			}
		}
	}
	return crc
}

// ParseAddress parses raw (wc:hex) and friendly TON address forms.
func ParseAddress(input string) (*Address, error) {
	value := strings.TrimSpace(input)
	if value == "" {
		return nil, errors.New("empty address")
	}
	if match := rawAddressPattern.FindStringSubmatch(value); match != nil {
		wc, err := strconv.Atoi(match[1])
		if err != nil || (wc != 0 && wc != -1) {
			return nil, errors.New("unsupported workchain")
		}
		hash, err := hex.DecodeString(match[2])
		if err != nil || len(hash) != 32 {
			return nil, errors.New("invalid address hash")
		}
		a := &Address{Workchain: wc}
		copy(a.Hash[:], hash)
		return a, nil
	}
	if len(value) != 48 || strings.ContainsAny(value, "+/=") {
		return nil, errors.New("invalid TON address")
	}
	raw, err := base64.RawURLEncoding.DecodeString(value)
	if err != nil || len(raw) != 36 {
		return nil, errors.New("invalid friendly TON address")
	}
	want := uint16(raw[34])<<8 | uint16(raw[35])
	if crc16(raw[:34]) != want {
		return nil, errors.New("TON address checksum mismatch")
	}
	base := raw[0] & 0x7f
	if base != 0x11 && base != 0x51 {
		return nil, errors.New("invalid friendly TON address tag")
	}
	wc := 0
	if raw[1] == 0xff {
		wc = -1
	} else {
		wc = int(raw[1])
	}
	if wc != 0 && wc != -1 {
		return nil, errors.New("unsupported workchain")
	}
	a := &Address{Workchain: wc}
	copy(a.Hash[:], raw[2:34])
	return a, nil
}

func (a *Address) Raw() string {
	if a == nil {
		return ""
	}
	return fmt.Sprintf("%d:%s", a.Workchain, hex.EncodeToString(a.Hash[:]))
}

func (a *Address) String() string {
	if a == nil {
		return ""
	}
	out := make([]byte, 36)
	out[0] = 0x11
	out[1] = byte(a.Workchain)
	copy(out[2:34], a.Hash[:])
	crc := crc16(out[:34])
	out[34] = byte(crc >> 8)
	out[35] = byte(crc)
	return base64.RawURLEncoding.EncodeToString(out)
}

// NormalizeAddress returns the canonical raw "wc:hex64" address.
func NormalizeAddress(input string) (string, error) {
	a, err := ParseAddress(input)
	if err != nil {
		return "", err
	}
	return a.Raw(), nil
}

// SameAddress compares two TON addresses by their canonical raw form.
func SameAddress(a, b string) bool {
	na, errA := NormalizeAddress(a)
	nb, errB := NormalizeAddress(b)
	return errA == nil && errB == nil && na == nb
}

package a9

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/xssnick/tonutils-go/tvm/cell"
)

const (
	Mainnet = "-239"
	Testnet = "-3"

	ProofMaxSkewSec     int64 = 600
	maxStateInitEncoded       = 96 * 1024
	maxStateInitCells         = 4096
	walletTgHash              = "9149ae51c1e4689710cebf7830297b16acfbadb363a920a537893e7ffeeca768"
)

type knownWallet struct {
	version   string
	keyOffset uint
}

var knownWallets = map[string]knownWallet{
	"b61041a58a7980b946e8fb9e198e3c904d24799ffa36574ea4251c41a566f581": {"v3r1", 64},
	"84dafa449f98a6987789ba232358072bc0f76dc4524002a5d0918b9a75d2d599": {"v3r2", 64},
	"feb5ff6820e2ff0d9483e7e0d62c817d846789fb4ae580c878866d959dabd5c0": {"v4r2", 64},
	"e4cf3b2f4c6d6a61ea0f2b5447d266785b26af3637db2deee6bcd1aa826f3412": {"v5beta", 1 + 32 + 80},
	"20834b7b72b112147e1b2fb457b84e74d1a30f04f737d4f62a668e9552d2b72f": {"v5r1", 1 + 32 + 32},
}

// Proof is the subset of the TON Connect ton_proof payload accepted by 3API.
type Proof struct {
	Timestamp int64       `json:"timestamp"`
	Domain    ProofDomain `json:"domain"`
	Signature string      `json:"signature"`
	Payload   string      `json:"payload"`
}

type ProofDomain struct {
	LengthBytes int    `json:"lengthBytes"`
	Value       string `json:"value"`
}

// VerifyInput is the server-side input for verifying wallet control.
type VerifyInput struct {
	Address         string
	Network         string
	PublicKey       string
	WalletStateInit string
	Proof           Proof
	ExpectedNetwork string
	AllowedDomain   string
	ExpectedPayload string
	Now             time.Time
}

// VerifyResult is returned after a successful ton_proof verification.
type VerifyResult struct {
	WalletRaw      string
	WalletFriendly string
	PublicKeyHex   string
	WalletVersion  string
	Network        string
}

type decodedStateInit struct {
	addressHashHex   string
	codeHash         string
	version          string
	publicKeyHex     string
	walletKind       string
	chainID          string
	signatureAllowed bool
}

// VerifyTonProof verifies a TON Connect proof using the same StateInit/code-hash
// trust boundary as the A9 project. Unknown wallet contracts and WalletTg are
// intentionally rejected until separately reviewed.
func VerifyTonProof(in VerifyInput) (*VerifyResult, error) {
	if in.ExpectedNetwork == "" {
		return nil, errors.New("A9 network is not configured")
	}
	if in.Network != in.ExpectedNetwork {
		return nil, errors.New("wallet network does not match configured network")
	}
	addr, err := ParseAddress(in.Address)
	if err != nil {
		return nil, fmt.Errorf("invalid wallet address: %w", err)
	}
	if addr.Workchain != 0 {
		return nil, errors.New("only basechain wallets are supported")
	}
	if in.ExpectedNetwork == Mainnet && in.WalletStateInit == "" {
		return nil, errors.New("walletStateInit is required")
	}
	init, err := inspectStateInit(in.WalletStateInit)
	if err != nil {
		return nil, err
	}
	if init.addressHashHex != hex.EncodeToString(addr.Hash[:]) {
		return nil, errors.New("walletStateInit does not derive the wallet address")
	}
	if init.walletKind != "standard" {
		return nil, errors.New("unsupported wallet contract")
	}
	if init.version == "v5r1" {
		if !init.signatureAllowed {
			return nil, errors.New("v5r1 wallet has signature authentication disabled")
		}
		if init.chainID != in.ExpectedNetwork {
			return nil, errors.New("v5r1 wallet_id belongs to another network")
		}
	}
	if in.PublicKey != "" && !strings.EqualFold(in.PublicKey, init.publicKeyHex) {
		return nil, errors.New("reported publicKey does not match walletStateInit")
	}
	proof := in.Proof
	if proof.Payload == "" || proof.Payload != in.ExpectedPayload {
		return nil, errors.New("proof payload does not match the issued challenge")
	}
	domain := strings.ToLower(strings.TrimSpace(proof.Domain.Value))
	if domain == "" || domain != strings.ToLower(strings.TrimSpace(in.AllowedDomain)) {
		return nil, errors.New("proof domain is not allowed")
	}
	if proof.Domain.LengthBytes != len([]byte(proof.Domain.Value)) || !utf8.ValidString(proof.Domain.Value) {
		return nil, errors.New("proof domain length is invalid")
	}
	nowSec := in.Now.Unix()
	if in.Now.IsZero() {
		nowSec = time.Now().Unix()
	}
	if proof.Timestamp <= 0 || math.Abs(float64(nowSec-proof.Timestamp)) > float64(ProofMaxSkewSec) {
		return nil, errors.New("proof timestamp is outside the accepted window")
	}
	sig, err := decodeProofSignature(proof.Signature)
	if err != nil || len(sig) != ed25519.SignatureSize {
		return nil, errors.New("proof signature is malformed")
	}
	pub, err := hex.DecodeString(init.publicKeyHex)
	if err != nil || len(pub) != ed25519.PublicKeySize {
		return nil, errors.New("wallet public key is invalid")
	}
	if err := verifySignature(pub, sig, addr, proof); err != nil {
		return nil, err
	}
	return &VerifyResult{
		WalletRaw:      addr.Raw(),
		WalletFriendly: addr.String(),
		PublicKeyHex:   init.publicKeyHex,
		WalletVersion:  init.version,
		Network:        in.ExpectedNetwork,
	}, nil
}

func decodeProofSignature(value string) ([]byte, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, errors.New("empty signature")
	}
	if b, err := base64.StdEncoding.DecodeString(value); err == nil {
		return b, nil
	}
	if b, err := base64.RawStdEncoding.DecodeString(value); err == nil {
		return b, nil
	}
	return base64.RawURLEncoding.DecodeString(value)
}

func inspectStateInit(encoded string) (*decodedStateInit, error) {
	encoded = strings.TrimSpace(encoded)
	if encoded == "" || len(encoded) > maxStateInitEncoded {
		return nil, errors.New("walletStateInit is empty or too large")
	}
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		raw, err = base64.RawStdEncoding.DecodeString(encoded)
	}
	if err != nil {
		raw, err = base64.RawURLEncoding.DecodeString(encoded)
	}
	if err != nil {
		return nil, errors.New("walletStateInit is not valid base64")
	}
	roots, err := cell.FromBOCMultiRoot(raw)
	if err != nil || len(roots) != 1 {
		return nil, errors.New("walletStateInit is not a single-root BoC")
	}
	root := roots[0]
	if int(root.BitsSize()) > maxStateInitCells*1024 || int(root.RefsNum()) > 4 {
		return nil, errors.New("walletStateInit is too large")
	}
	slice, err := root.BeginParse()
	if err != nil {
		return nil, errors.New("walletStateInit is unreadable")
	}
	// StateInit: split_depth:(Maybe (## 5)) special:(Maybe TickTock) code data library
	if bit, err := slice.LoadBoolBit(); err != nil {
		return nil, err
	} else if bit {
		if _, err := slice.LoadUInt(5); err != nil {
			return nil, err
		}
	}
	if bit, err := slice.LoadBoolBit(); err != nil {
		return nil, err
	} else if bit {
		if _, err := slice.LoadUInt(2); err != nil {
			return nil, err
		}
	}
	code, err := loadMaybeCell(slice)
	if err != nil || code == nil {
		return nil, errors.New("walletStateInit has no code")
	}
	data, err := loadMaybeCell(slice)
	if err != nil || data == nil {
		return nil, errors.New("walletStateInit has no data")
	}
	if bit, err := slice.LoadBoolBit(); err != nil {
		return nil, err
	} else if bit {
		if _, err := loadMaybeCell(slice); err != nil {
			return nil, errors.New("walletStateInit library is invalid")
		}
	}
	if slice.BitsLeft() != 0 || slice.RefsNum() != 0 {
		return nil, errors.New("walletStateInit has trailing content")
	}
	codeID, err := walletCodeIdentity(code)
	if err != nil {
		return nil, err
	}
	out := &decodedStateInit{
		addressHashHex: hex.EncodeToString(root.Hash()),
		codeHash:       codeID,
	}
	if known, ok := knownWallets[codeID]; ok {
		dataSlice, err := data.BeginParse()
		if err != nil {
			return nil, errors.New("wallet data is unreadable")
		}
		if known.keyOffset > 0 {
			if _, err := dataSlice.LoadSlice(known.keyOffset); err != nil {
				return nil, errors.New("wallet data is shorter than expected")
			}
		}
		pub, err := dataSlice.LoadSlice(256)
		if err != nil {
			return nil, errors.New("wallet public key is missing")
		}
		out.walletKind = "standard"
		out.version = known.version
		out.publicKeyHex = hex.EncodeToString(pub)
		if known.version == "v5r1" {
			d, err := data.BeginParse()
			if err != nil {
				return nil, err
			}
			allowed, err := d.LoadBoolBit()
			if err != nil {
				return nil, errors.New("v5r1 signature flag is missing")
			}
			out.signatureAllowed = allowed
			if _, err := d.LoadUInt(32); err != nil {
				return nil, errors.New("v5r1 sequence number is missing")
			}
			walletID, err := d.LoadUInt(32)
			if err != nil {
				return nil, errors.New("v5r1 wallet_id is missing")
			}
			out.chainID = decodeV5R1WalletID(uint32(walletID))
			if _, err := dataSlice.LoadBoolBit(); err != nil {
				return nil, errors.New("v5r1 extensions dictionary flag is missing")
			}
		}
		return out, nil
	}
	if codeID == walletTgHash {
		out.walletKind = "wallet_tg"
		return out, nil
	}
	out.walletKind = "unsupported"
	return out, nil
}

func loadMaybeCell(slice *cell.Slice) (*cell.Cell, error) {
	bit, err := slice.LoadBoolBit()
	if err != nil || !bit {
		return nil, err
	}
	return slice.LoadRefCell()
}

func walletCodeIdentity(code *cell.Cell) (string, error) {
	if code == nil {
		return "", errors.New("wallet code is missing")
	}
	if code.GetType() == cell.LibraryCellType {
		if code.BitsSize() != 264 {
			return "", errors.New("invalid library wallet code")
		}
		s, err := code.BeginParse()
		if err != nil {
			return "", err
		}
		if _, err := s.LoadUInt(8); err != nil {
			return "", err
		}
		hash, err := s.LoadSlice(256)
		if err != nil {
			return "", err
		}
		return hex.EncodeToString(hash), nil
	}
	return hex.EncodeToString(code.Hash()), nil
}

func decodeV5R1WalletID(walletID uint32) string {
	const (
		baseMainnet uint32 = 0x7fffff11
		baseTestnet uint32 = 0x7ffffffd
	)
	if (walletID^baseMainnet)&0xffffffff < 128 {
		return Mainnet
	}
	if (walletID^baseTestnet)&0xffffffff < 128 {
		return Testnet
	}
	return ""
}

func verifySignature(pub, sig []byte, addr *Address, proof Proof) error {
	domain := []byte(proof.Domain.Value)
	payload := []byte(proof.Payload)
	message := make([]byte, 0, 32+4+4+len(domain)+8+len(domain)+len(payload))
	message = append(message, []byte("ton-proof-item-v2/")...)
	var wc [4]byte
	binary.BigEndian.PutUint32(wc[:], uint32(addr.Workchain))
	message = append(message, wc[:]...)
	message = append(message, addr.Hash[:]...)
	var length [4]byte
	binary.LittleEndian.PutUint32(length[:], uint32(len(domain)))
	message = append(message, length[:]...)
	message = append(message, domain...)
	var ts [8]byte
	binary.LittleEndian.PutUint64(ts[:], uint64(proof.Timestamp))
	message = append(message, ts[:]...)
	message = append(message, payload...)
	messageHash := sha256.Sum256(message)
	full := make([]byte, 0, 2+len("ton-connect")+32)
	full = append(full, 0xff, 0xff)
	full = append(full, []byte("ton-connect")...)
	full = append(full, messageHash[:]...)
	digest := sha256.Sum256(full)
	if !ed25519.Verify(pub, digest[:], sig) {
		return errors.New("proof signature does not match wallet key")
	}
	return nil
}

// ParseProofForStorage is used by tests to validate proof JSON shape without
// exposing extra semantics on the verification path.
func ParseProofForStorage(raw []byte) (Proof, error) {
	var p Proof
	if err := json.Unmarshal(raw, &p); err != nil {
		return p, err
	}
	return p, nil
}

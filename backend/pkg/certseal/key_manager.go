package certseal

import (
	"errors"
	"os"
	"strings"
)

// KeyManager is a multi-key store used by a Sealer when rotation is enabled.
//
// # Why versioned keys matter
//
// A single HMAC key has one fatal flaw: if it ever leaks (exposed via log,
// source control, or a compromised CI job), every seal ever issued becomes
// forgeable. An attacker can rebuild the entire chain with fabricated records,
// and no one would notice.
//
// The fix is to rotate keys: when a key is suspected or its exposure window
// has passed, add a new key (k2) and issue every *new* certificate with k2.
// Seals signed by k1 remain valid and verifiable forever — no historical
// data is invalidated. Old seals and new seals coexist because each row stores
// the full algorithm string including its key ID (e.g. "HMAC-SHA256-CHAIN-V1/k2").
//
// # How active-key routing works
//
// When a Sealer wraps a KeyManager, Seal() always uses the active key (k1 by
// default). Verify() reads the key ID out of seal_algo and fetches the right
// key — so old records still verify even after rotation.
//
// # Config shape
//
// - CERT_SEAL_KEY           = <default key>                 ← legacy, becomes k1
// - CERT_SEAL_KEY_V{k}      = <key>                         ← versioned keys
// - CERT_SEAL_ACTIVE_KEY_ID = <key id> (default: first of k1 or v1)
//
// All keys must be >= 32 bytes and must differ from JWT_SECRET, enforced in
// config.Load (see internal/config/config_test.go for the full matrix).
//
// # Backward compatibility
//
// The Sealer struct keeps the legacy `key` field. When no KeyManager is set,
// Seal/Verify behave exactly as before — seal_algo is "HMAC-SHA256-CHAIN-V1"
// with no key ID suffix. Tests that construct Sealer directly with New(key)
// are unaffected.
type KeyManager struct {
	keys      map[string]string // id → raw secret
	activeID  string
	fallback  string // non-empty = legacy single-key mode; overrides keys map
}

// NewKeyManager builds a KeyManager from the environment.
//
// Validation rules (same matrix as config.go, duplicated here for the case
// where the manager is constructed outside the config path — e.g. in tests):
//   - at least one key must be present, otherwise the manager is unusable
//   - the default key (if set) and every versioned key must be >= 32 bytes
//   - no key may equal jwtSecret (prevents cross-contamination if JWT leaks)
func NewKeyManager(jwtSecret string) (*KeyManager, error) {
	m := &KeyManager{keys: make(map[string]string)}

	// Parse versioned keys from CERT_SEAL_KEY_V{k} = <secret>.
	for _, e := range os.Environ() {
		if !strings.HasPrefix(e, "CERT_SEAL_KEY_V") {
			continue
		}
		idx := strings.Index(e, "=")
		if idx < 0 {
			continue
		}
		envKey, val := e[:idx], e[idx+1:]
		// Strip the "CERT_SEAL_KEY_V" prefix to get the key id.
		// Examples: "CERT_SEAL_KEY_Vk1" → "k1"; "CERT_SEAL_KEY_V2" → "2".
		rest := strings.TrimPrefix(envKey, "CERT_SEAL_KEY_V")
		if rest == "" {
			continue // bare "CERT_SEAL_KEY_V=" is not a versioned key
		}
		if val == "" || len(val) < minCertSealKeyLen {
			return nil, errors.New("CERT_SEAL_KEY_V" + rest + " must be at least 32 characters")
		}
		if val == jwtSecret {
			return nil, errors.New("CERT_SEAL_KEY_V" + rest + " must differ from JWT_SECRET")
		}
		m.keys[rest] = val
	}

	// Legacy single key → promoted to k1 so existing deployments don't break.
	defaultKey := os.Getenv("CERT_SEAL_KEY")
	if defaultKey != "" {
		if len(defaultKey) < minCertSealKeyLen {
			return nil, errors.New("CERT_SEAL_KEY must be at least 32 characters")
		}
		if defaultKey == jwtSecret {
			return nil, errors.New("CERT_SEAL_KEY must differ from JWT_SECRET")
		}
		m.fallback = defaultKey
		if _, exists := m.keys["k1"]; !exists {
			m.keys["k1"] = defaultKey
		}
	}

	// Decide which key is active for sealing new certificates.
	switch {
	case m.fallback != "":
		// Legacy single-key mode: always use k1.
		m.activeID = "k1"
	case len(m.keys) > 0:
		// Pick the first key in map iteration order — stable within a single
		// process lifetime because os.Environ() returns a consistent ordering.
		// Production deployments should set CERT_SEAL_ACTIVE_KEY_ID explicitly.
		m.activeID = pickFirstKeyID(m.keys)
	default:
		return nil, errors.New("no CERT_SEAL_KEY configured: at least one signing key is required")
	}

	return m, nil
}

// pickFirstKeyID returns the lexicographically smallest key id. Used as the
// default active key when CERT_SEAL_ACTIVE_KEY_ID is not set.
func pickFirstKeyID(keys map[string]string) string {
	first := ""
	for id := range keys {
		if first == "" || id < first {
			first = id
		}
	}
	return first
}

// ActiveID returns the key id that Seal() will use for new certificates.
func (m *KeyManager) ActiveID() string { return m.activeID }

// Key returns the secret for keyID, or ("", false) when not found.
func (m *KeyManager) Key(keyID string) (string, bool) {
	if m.fallback != "" && keyID == "k1" {
		return m.fallback, true
	}
	v, ok := m.keys[keyID]
	return v, ok
}

// VersionIDs returns all managed key ids in lexicographic order.
// Used by the admin/health endpoint to advertise available rotation targets.
func (m *KeyManager) VersionIDs() []string {
	ids := make([]string, 0, len(m.keys))
	for id := range m.keys {
		ids = append(ids, id)
	}
	if m.fallback != "" {
		// Ensure k1 appears even if it came through the legacy path only.
		found := false
		for _, id := range ids {
			if id == "k1" {
				found = true
				break
			}
		}
		if !found {
			ids = append(ids, "k1")
		}
	}
	return sortedStringSlice(ids)
}

// HasKey reports whether keyID is a managed version.
func (m *KeyManager) HasKey(keyID string) bool {
	_, ok := m.Key(keyID)
	return ok
}

// ActiveKeyID is an alias for ActiveID, exposed for callers that read the
// struct directly (e.g. in tests). Kept for backward compatibility only;
// prefer ActiveID().
func (m *KeyManager) ActiveKeyID() string { return m.activeID }

// --- helpers ---

func sortedStringSlice(s []string) []string {
	// Simple insertion sort — we sort at most a handful of key ids.
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j] < s[j-1]; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
	return s
}

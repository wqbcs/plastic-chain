package eidas

import (
	"bytes"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"time"

	"github.com/digitorus/pkcs7"
)

// Constants for algorithms.
const (
	AlgoAdES  = "ades"
	AlgoQSeal = "qseal"
	AlgoNone  = "none"
)

// QSealOID is the OID for qualified seal.
var QSealOID = asn1.ObjectIdentifier{1, 3, 6, 1, 4, 1, 36405, 1, 1}

// SealInput contains the data to be sealed.
type SealInput struct {
	BatchNo     string    `json:"batch_no"`
	SealHash    string    `json:"seal_hash,omitempty"`
	PayloadHash string    `json:"payload_hash"`
	SubjectID   uint64    `json:"subject_id"`
	SubjectName string    `json:"subject_name"`
	IssuedAt    time.Time `json:"issued_at"`
}

// SealOutput contains the sealing result.
type SealOutput struct {
	SealHash         string   `json:"seal_hash"`
	// SignedPayload is the exact byte sequence that was signed — the canonical
	// JSON rendering of the SealInput. It must be persisted alongside SealHash:
	// RSA verification is mathematically impossible without the signed bytes,
	// and re-deriving them later is unsafe (SealInput carries fields such as
	// IssuedAt that are not persisted). Storing "what was signed" keeps
	// verification exact across future changes to SealInput.
	SignedPayload    string   `json:"signed_payload"`
	Algo             string   `json:"algo"`
	CertSubject      string   `json:"cert_subject"`
	CertIssuer       string   `json:"cert_issuer"`
	CertSerialNumber string   `json:"cert_serial_number"`
	CertPEM          string   `json:"cert_pem"`
	TSAInfo          *TSAInfo `json:"tsa_info,omitempty"`
	CreatedAt        time.Time `json:"created_at"`
}

// TSAInfo contains timestamp authority information.
type TSAInfo struct {
	Version      int      `json:"version"`
	TokenBase64  string   `json:"token_base64"`
	GenTime      time.Time `json:"gen_time"`
	SerialNumber *big.Int `json:"serial_number,omitempty"`
	Accuracy     accuracy `json:"accuracy,omitempty"`
}

// timeStampResp represents an RFC 3161 timestamp response.
type timeStampResp struct {
	Status         pkiStatusInfo `asn1:"tag:0"`
	TimeStampToken asn1.RawValue `asn1:"tag:1,optional"`
}

// Manager handles EIDAS sealing and verification.
type Manager struct {
	certPEM      string
	privateKey   *rsa.PrivateKey
	keyID        string
	tsaURL       string
	certificate  *x509.Certificate
	serialNumber *big.Int
	enabled      bool
}

// ASN.1 types for CMS and TSA.
type pkiStatusInfo struct {
	Status int `asn1:"tag:0"`
}

type algorithmIdentifier struct {
	Algorithm  asn1.ObjectIdentifier `asn1:"id:0"`
	Parameters asn1.RawValue         `asn1:"id:1,optional"`
}

type messageImprint struct {
	HashAlgorithm algorithmIdentifier `asn1:"id:0"`
	HashedMessage []byte              `asn1:"id:1"`
}

type accuracy struct {
	Seconds int `asn1:"optional"`
	Millis  int `asn1:"optional,default=0"`
	Micros  int `asn1:"optional,default=0"`
}

type TSTInfo struct {
	Version        int                 `asn1:"tag:0"`
	Policy         asn1.ObjectIdentifier `asn1:"tag:1"`
	MessageImprint messageImprint      `asn1:"tag:2"`
	SerialNumber   *big.Int            `asn1:"tag:3"`
	GenTime        time.Time           `asn1:"tag:4"`
	Accuracy       accuracy            `asn1:"tag:5,optional"`
}

type signerInfoWithTST struct {
	Version                 int                `asn1:"tag:0"`
	Serial                  int                `asn1:"tag:1"`
	DigestAlgorithm         algorithmIdentifier `asn1:"tag:2"`
	DigestEncryptionAlgorithm algorithmIdentifier `asn1:"tag:3"`
	EncryptedDigest         []byte             `asn1:"tag:4"`
	TSTInfo                 TSTInfo            `asn1:"tag:5,explicit,optional"`
}

type encapContentInfo struct {
	EContentType asn1.ObjectIdentifier `asn1:"tag:0"`
	EContent     asn1.RawValue         `asn1:"tag:0,explicit,optional"`
}

type signedData struct {
	Version          int             `asn1:"tag:0"`
	CertificateSet   asn1.RawValue   `asn1:"tag:0,set,explicit,optional"`
	EncapContentInfo encapContentInfo `asn1:"tag:1"`
	SignerInfos      []signerInfoWithTST `asn1:"tag:3,set"`
}

type contentInfo struct {
	ContentType asn1.ObjectIdentifier `asn1:"tag:0"`
	Content     asn1.RawValue         `asn1:"tag:0,explicit,optional"`
}

// NewManager creates a new EIDAS manager with the provided certificate and key.
func NewManager(certPEM, keyPEM, keyID string) (*Manager, error) {
	certBlock, _ := pem.Decode([]byte(certPEM))
	if certBlock == nil {
		return nil, fmt.Errorf("invalid certificate PEM")
	}

	keyBlock, _ := pem.Decode([]byte(keyPEM))
	if keyBlock == nil {
		return nil, fmt.Errorf("invalid private key PEM")
	}

	cert, err := x509.ParseCertificate(certBlock.Bytes)
	if err != nil {
		return nil, fmt.Errorf("failed to parse certificate: %w", err)
	}

	privKey, err := x509.ParsePKCS8PrivateKey(keyBlock.Bytes)
	if err != nil {
		return nil, fmt.Errorf("failed to parse private key: %w", err)
	}

	rsaKey, ok := privKey.(*rsa.PrivateKey)
	if !ok {
		return nil, fmt.Errorf("private key is not RSA")
	}

	return &Manager{
		certPEM:      string(certPEM),
		privateKey:   rsaKey,
		keyID:        keyID,
		certificate:  cert,
		serialNumber: cert.SerialNumber,
		enabled:      true,
	}, nil
}

// NewTestManager creates a manager for testing with a self-signed certificate.
func NewTestManager(keyID string) (*Manager, error) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return nil, fmt.Errorf("rsa.GenerateKey: %w", err)
	}

	template := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject: pkix.Name{
			CommonName: "Test DPP Organization",
		},
		NotBefore:             time.Now().Add(-24 * time.Hour),
		NotAfter:              time.Now().Add(24 * time.Hour),
		KeyUsage:              x509.KeyUsageDigitalSignature,
		BasicConstraintsValid: true,
	}

	certDER, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		return nil, fmt.Errorf("CreateCertificate: %w", err)
	}

	certPEM := string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: certDER}))
	keyPEM := string(pem.EncodeToMemory(&pem.Block{
		Type:  "PRIVATE KEY",
		Bytes: marshalPKCS8(key),
	}))

	return NewManager(certPEM, keyPEM, keyID)
}

func marshalPKCS8(key *rsa.PrivateKey) []byte {
	b, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		panic(err)
	}
	return b
}

// Enabled returns whether the manager is enabled.
func (m *Manager) Enabled() bool {
	return m.enabled
}

// KeyID returns the key identifier.
func (m *Manager) KeyID() string {
	return m.keyID
}

// CertSerialNumber returns the certificate serial number.
func (m *Manager) CertSerialNumber() string {
	if m.serialNumber == nil {
		return ""
	}
	return m.serialNumber.Text(16)
}

// CertPEM returns the certificate PEM.
func (m *Manager) CertPEM() string {
	return m.certPEM
}

// Algo returns the algorithm identifier.
func (m *Manager) Algo() string {
	if !m.enabled {
		return AlgoNone
	}
	if m.isQualified() {
		return AlgoQSeal + "/" + m.keyID
	}
	return AlgoAdES + "/" + m.keyID
}

// SetTSAURL sets the timestamp authority URL.
func (m *Manager) SetTSAURL(url string) {
	m.tsaURL = url
}

func (m *Manager) isQualified() bool {
	if m.certificate == nil {
		return false
	}
	for _, ext := range m.certificate.Extensions {
		if ext.Id.Equal(QSealOID) {
			return true
		}
	}
	return false
}

// Seal creates a digital seal for the given input.
func (m *Manager) Seal(input SealInput) (*SealOutput, error) {
	if !m.enabled {
		return nil, fmt.Errorf("eidas manager is disabled")
	}

	data, err := canonicalJSON(input)
	if err != nil {
		return nil, fmt.Errorf("canonicalJSON: %w", err)
	}

	hash := sha256.Sum256(data)
	signature, err := rsa.SignPKCS1v15(rand.Reader, m.privateKey, crypto.SHA256, hash[:])
	if err != nil {
		return nil, fmt.Errorf("sign: %w", err)
	}

	sealHash := base64.StdEncoding.EncodeToString(signature)

	output := &SealOutput{
		SealHash:         sealHash,
		SignedPayload:    string(data),
		Algo:             m.Algo(),
		CertSubject:      m.certificate.Subject.CommonName,
		CertIssuer:       m.certificate.Issuer.CommonName,
		CertSerialNumber: m.CertSerialNumber(),
		CertPEM:          m.certPEM,
		CreatedAt:        time.Now().UTC(),
	}

	// Request TSA timestamp if URL is configured
	if m.tsaURL != "" {
		token, info, err := m.requestTimestamp(hash[:])
		if err == nil && token != nil {
			output.TSAInfo = info
		}
	}

	return output, nil
}

// SealCMSData signs the message and returns CMS DER.
func (m *Manager) SealCMSData(msg []byte) ([]byte, error) {
	hash := sha256.Sum256(msg)
	signature, err := rsa.SignPKCS1v15(rand.Reader, m.privateKey, crypto.SHA256, hash[:])
	if err != nil {
		return nil, fmt.Errorf("sign: %w", err)
	}
	return m.buildCMSData(msg, signature)
}

func (m *Manager) buildCMSData(msg, signature []byte) ([]byte, error) {
	certDER := m.certificate.Raw

	sd := signedData{
		Version: 1,
		CertificateSet: asn1.RawValue{
			Bytes: certDER,
			Tag:   0,
		},
		EncapContentInfo: encapContentInfo{
			EContentType: asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 7, 1}, // data
			EContent:     asn1.RawValue{Class: 2, Tag: 0, IsCompound: true, Bytes: msg},
		},
		SignerInfos: []signerInfoWithTST{
			{
				Version: 1,
				Serial:  1,
				DigestAlgorithm: algorithmIdentifier{
					Algorithm:  asn1.ObjectIdentifier{2, 16, 840, 1, 101, 3, 4, 2, 1}, // SHA-256
					Parameters: asn1.RawValue{Tag: 5}, // NULL
				},
				DigestEncryptionAlgorithm: algorithmIdentifier{
					Algorithm:  asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 1, 11}, // SHA256WithRSA
					Parameters: asn1.RawValue{Tag: 5},
				},
				EncryptedDigest: signature,
			},
		},
	}

	ci := contentInfo{
		ContentType: asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 7, 2}, // signedData
		Content: asn1.RawValue{
			Bytes:      func() []byte { b, _ := asn1.Marshal(sd); return b }(),
			Class:      2,
			Tag:        0,
			IsCompound: true,
		},
	}

	return asn1.Marshal(ci)
}

// rsaPublicKey returns the RSA public key of the sealing certificate.
func (m *Manager) rsaPublicKey() (*rsa.PublicKey, error) {
	if m.certificate == nil {
		return nil, fmt.Errorf("sealing certificate is not loaded")
	}
	pub, ok := m.certificate.PublicKey.(*rsa.PublicKey)
	if !ok {
		return nil, fmt.Errorf("certificate public key is not RSA")
	}
	return pub, nil
}

// VerifySeal performs the real RSA PKCS#1 v1.5 verification of a seal over
// the exact bytes that were signed.
//
// This is the only verification primitive in this package that carries
// cryptographic meaning: it checks the mathematical relation between the
// certificate public key, the signed payload and the signature. Any caller
// that cannot supply the signed payload cannot verify anything — such a
// caller must report "indeterminate", never "valid".
func (m *Manager) VerifySeal(signedPayload []byte, sealHashBase64 string) error {
	if !m.enabled {
		return fmt.Errorf("eidas manager is disabled")
	}
	if len(signedPayload) == 0 {
		return fmt.Errorf("signed payload is empty: a signature cannot be verified without the bytes that were signed")
	}
	sealBytes, err := base64.StdEncoding.DecodeString(sealHashBase64)
	if err != nil {
		return fmt.Errorf("decode seal: %w", err)
	}
	pub, err := m.rsaPublicKey()
	if err != nil {
		return err
	}
	hash := sha256.Sum256(signedPayload)
	if err := rsa.VerifyPKCS1v15(pub, crypto.SHA256, hash[:], sealBytes); err != nil {
		return fmt.Errorf("seal signature verification failed: %w", err)
	}
	return nil
}

// Verify checks if the seal is valid for the given input.
//
// output.SignedPayload (persisted at seal time) is preferred because it is
// byte-exact; when absent (legacy rows) the canonical rendering of input is
// recomputed, which is only equivalent if every SealInput field is
// reconstructible at verification time.
func (m *Manager) Verify(input SealInput, output *SealOutput) (bool, error) {
	if !m.enabled {
		return false, fmt.Errorf("eidas manager is disabled")
	}
	if output == nil {
		return false, fmt.Errorf("seal output is nil: nothing to verify against")
	}

	signed := []byte(output.SignedPayload)
	if len(signed) == 0 {
		var err error
		signed, err = canonicalJSON(input)
		if err != nil {
			return false, fmt.Errorf("canonicalJSON: %w", err)
		}
	}

	if err := m.VerifySeal(signed, output.SealHash); err != nil {
		return false, nil
	}
	return true, nil
}

// VerifySignatureOnly verifies a seal against the certificate serial number
// AND the bytes that were signed.
//
// signedPayload is mandatory. A signature is only meaningful relative to the
// content it covers; checking length or decodability (as an earlier revision
// did) proves nothing and must never be reported as "valid". Callers that do
// not have the signed bytes must return "indeterminate" instead.
func (m *Manager) VerifySignatureOnly(sealHashBase64, serialNumber string, signedPayload []byte) error {
	if !m.enabled {
		return fmt.Errorf("eidas manager is disabled")
	}

	// Verify serial number matches our certificate
	if serialNumber != m.CertSerialNumber() {
		return fmt.Errorf("serial number mismatch")
	}

	return m.VerifySeal(signedPayload, sealHashBase64)
}

// VerifyWithChain verifies CMS with certificate chain.
func (m *Manager) VerifyWithChain(cmsBase64 string, pool *x509.CertPool) error {
	cmsBytes, err := base64.StdEncoding.DecodeString(cmsBase64)
	if err != nil {
		return fmt.Errorf("decode CMS: %w", err)
	}

	p7, err := pkcs7.Parse(cmsBytes)
	if err != nil {
		return fmt.Errorf("parse CMS: %w", err)
	}

	return p7.VerifyWithChain(pool)
}

// canonicalJSON produces deterministic JSON for signing.
func canonicalJSON(input SealInput) ([]byte, error) {
	data := map[string]interface{}{
		"batch_no":     input.BatchNo,
		"payload_hash": input.PayloadHash,
		"subject_id":   input.SubjectID,
		"subject_name": input.SubjectName,
		"issued_at":    input.IssuedAt.UTC().Format(time.RFC3339),
	}
	if input.SealHash != "" {
		data["seal_hash"] = input.SealHash
	}

	return json.Marshal(data)
}

// requestTimestamp requests a timestamp from the TSA.
func (m *Manager) requestTimestamp(hash []byte) ([]byte, *TSAInfo, error) {
	if m.tsaURL == "" {
		return nil, nil, nil
	}

	reqBody, err := buildTSRequest(hash)
	if err != nil {
		return nil, nil, fmt.Errorf("buildTSRequest: %w", err)
	}

	resp, err := http.Post(m.tsaURL, "application/timestamp-query", bytes.NewReader(reqBody))
	if err != nil {
		return nil, nil, fmt.Errorf("TSA request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, nil, fmt.Errorf("TSA returned status %d", resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, nil, fmt.Errorf("read TSA response: %w", err)
	}

	token, info, err := parseTSResponse(body)
	if err != nil {
		return nil, nil, fmt.Errorf("parseTSResponse: %w", err)
	}

	return token, info, nil
}

// doTSARequest is an alias for requestTimestamp (used by tests).
func (m *Manager) doTSARequest(data []byte) ([]byte, error) {
	_, _, err := m.requestTimestamp(data)
	if err != nil {
		return nil, err
	}
	return data, nil
}

// buildTSRequest creates an RFC 3161 timestamp request.
func buildTSRequest(digest []byte) ([]byte, error) {
	mi := messageImprint{
		HashAlgorithm: algorithmIdentifier{
			Algorithm:  asn1.ObjectIdentifier{2, 16, 840, 1, 101, 3, 4, 2, 1}, // SHA-256
			Parameters: asn1.RawValue{Tag: 5},
		},
		HashedMessage: digest,
	}

	req := struct {
		MessageImprint messageImprint `asn1:"tag:0"`
		ReqPolicy      asn1.ObjectIdentifier `asn1:"tag:1,optional"`
		CRLs           asn1.RawValue `asn1:"tag:2,optional"`
	}{
		MessageImprint: mi,
		ReqPolicy:      asn1.ObjectIdentifier{1, 2, 3, 4, 5, 6},
	}

	return asn1.Marshal(req)
}

// parseTSResponse parses an RFC 3161 timestamp response.
func parseTSResponse(resp []byte) ([]byte, *TSAInfo, error) {
	var status struct {
		Status         int `asn1:"tag:0"`
		TimeStampToken asn1.RawValue `asn1:"tag:1,optional"`
	}
	_, err := asn1.Unmarshal(resp, &status)
	if err != nil {
		return nil, nil, fmt.Errorf("unmarshal status: %w", err)
	}

	if status.Status != 0 {
		return nil, nil, fmt.Errorf("TSA rejected request with status %d", status.Status)
	}

	if status.TimeStampToken.Bytes == nil {
		return nil, nil, fmt.Errorf("no timestamp token in response")
	}

	info, err := extractTSTInfo(status.TimeStampToken.Bytes)
	if err != nil {
		return nil, nil, fmt.Errorf("extractTSTInfo: %w", err)
	}

	return status.TimeStampToken.Bytes, info, nil
}

// extractTSTInfo extracts TSTInfo from a timestamp token.
func extractTSTInfo(token []byte) (*TSAInfo, error) {
	var ci contentInfo
	if _, err := asn1.Unmarshal(token, &ci); err != nil {
		return nil, fmt.Errorf("unmarshal content info: %w", err)
	}

	var sd signedData
	if _, err := asn1.Unmarshal(ci.Content.Bytes, &sd); err != nil {
		return nil, fmt.Errorf("unmarshal signed data: %w", err)
	}

	if len(sd.SignerInfos) != 1 {
		return nil, fmt.Errorf("expected exactly one signer info, got %d", len(sd.SignerInfos))
	}

	si := sd.SignerInfos[0]
	if si.TSTInfo.GenTime.IsZero() {
		return nil, fmt.Errorf("empty GenTime in TSTInfo")
	}

	info := &TSAInfo{
		Version:      si.TSTInfo.Version,
		GenTime:      si.TSTInfo.GenTime,
		SerialNumber: si.TSTInfo.SerialNumber,
		Accuracy:     si.TSTInfo.Accuracy,
	}
	return info, nil
}

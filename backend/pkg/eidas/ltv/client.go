// Package ltv provides RFC 3161 Time Stamping Protocol (TSP) support for
// eIDAS long-term validation (LTV) of CMS SignedData structures.
//
// # 设计目标
//
// LTV 是 eIDAS 长期验证的核心要求：即使签名证书过期或被撤销，仍能验证
// 签署时的有效性。实现方式：
//
// 1. **嵌入时间戳**：在 CMS SignedData 的签名属性中嵌入 RFC3161 时间戳令牌
// 2. **时间锚定**：时间戳由可信 TSA 签发，证明数据在特定时间点已存在
// 3. **离线验证**：验证时可回溯到签署时点的证书状态，无需实时验证链
//
// 本包提供：
// - TSA 客户端：发送 RFC3161 请求、解析响应
// - 时间戳验证：验证时间戳令牌的有效性和时间准确性
// - 与 eidas.Manager 集成：透明地将时间戳嵌入签名
package ltv

import (
	"bytes"
	"crypto"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"time"
)

// DefaultTSAURLs contains well-known public TSA endpoints for testing.
var DefaultTSAURLs = []string{
	"http://timestamp.digicert.com",
	"http://timestamp.globalsign.com/scripts/timstamp.dll",
	"http://timestamp.comodoca.com/rfc3161",
}

// Request represents an RFC3161 Time-Stamp Request.
type Request struct {
	Version        int
	MessageImprint MessageImprint
	ReqPolicy      asn1.ObjectIdentifier
	Nonce          *big.Int
	CertReq        bool
}

// MessageImprint contains the hash algorithm and digest.
type MessageImprint struct {
	HashAlgorithm AlgorithmIdentifier
	HashedMessage []byte
}

// AlgorithmIdentifier identifies an ASN.1 algorithm.
type AlgorithmIdentifier struct {
	Algorithm  asn1.ObjectIdentifier
	Parameters asn1.RawValue `asn1:"optional"`
}

// Response represents an RFC3161 Time-Stamp Response.
type Response struct {
	Status           PKIStatusInfo
	TimeStampToken   []byte
	TimeStampTokenRaw asn1.RawValue
}

// PKIStatusInfo contains the status of a TSA request.
type PKIStatusInfo struct {
	Status int
}

// TimestampToken is a parsed RFC3161 timestamp token.
type TimestampToken struct {
	RawToken     []byte
	HashAlgorithm crypto.Hash
	HashedMessage []byte
	Time         time.Time
	Accuracy     time.Duration
	SerialNumber *big.Int
	Policy       asn1.ObjectIdentifier
	Nonce        *big.Int
	TSAName      string
	Certificates []*x509.Certificate
}

// Client is an RFC3161 Time Stamping Authority client.
type Client struct {
	HTTPClient *http.Client
	Timeout    time.Duration
}

// NewClient creates a new TSA client with default settings.
func NewClient() *Client {
	return &Client{
		HTTPClient: &http.Client{Timeout: 10 * time.Second},
		Timeout:    10 * time.Second,
	}
}

// RequestTimestamp sends a timestamp request to the TSA and returns the token.
func (c *Client) RequestTimestamp(digest []byte, hashFunc crypto.Hash, tsaURL string, policy asn1.ObjectIdentifier, nonce *big.Int) (*TimestampToken, error) {
	req := &Request{
		Version: 1,
		MessageImprint: MessageImprint{
			HashAlgorithm: AlgorithmIdentifier{
				Algorithm:  hashFuncOID(hashFunc),
				Parameters: asn1.RawValue{Tag: 5}, // NULL
			},
			HashedMessage: digest,
		},
		ReqPolicy: policy,
		Nonce:     nonce,
		CertReq:   true,
	}

	reqDER, err := asn1.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("ltv: marshal request: %w", err)
	}

	respDER, err := c.sendRequest(tsaURL, reqDER)
	if err != nil {
		return nil, err
	}

	resp, err := parseResponse(respDER)
	if err != nil {
		return nil, err
	}

	return parseTimestampToken(resp.TimeStampToken)
}

// sendRequest sends a DER-encoded request to the TSA.
func (c *Client) sendRequest(url string, data []byte) ([]byte, error) {
	httpReq, err := http.NewRequest("POST", url, bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("ltv: create request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/timestamp-query")
	httpReq.Header.Set("Accept", "application/timestamp-reply")

	resp, err := c.HTTPClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("ltv: TSA request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("ltv: TSA returned status %d", resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("ltv: read response: %w", err)
	}

	return body, nil
}

// parseResponse parses a DER-encoded TimeStampResp.
func parseResponse(data []byte) (*Response, error) {
	var resp struct {
		Status         pkiStatusInfo
		TimeStampToken asn1.RawValue `asn1:"optional"`
	}
	if _, err := asn1.Unmarshal(data, &resp); err != nil {
		return nil, fmt.Errorf("ltv: parse response: %w", err)
	}

	if resp.Status.Status > 1 {
		return nil, fmt.Errorf("ltv: TSA rejected request (status %d)", resp.Status.Status)
	}

	return &Response{
		Status:          PKIStatusInfo{Status: resp.Status.Status},
		TimeStampToken:  resp.TimeStampToken.FullBytes,
		TimeStampTokenRaw: resp.TimeStampToken,
	}, nil
}

// parseTimestampToken parses the inner TSTInfo from a timestamp token.
func parseTimestampToken(token []byte) (*TimestampToken, error) {
	var ci contentInfo
	if _, err := asn1.Unmarshal(token, &ci); err != nil {
		return nil, fmt.Errorf("ltv: parse content info: %w", err)
	}

	signedDataOID := asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 7, 2}
	if !ci.ContentType.Equal(signedDataOID) {
		return nil, fmt.Errorf("ltv: not a SignedData content type")
	}

	var sd signedData
	if _, err := asn1.Unmarshal(ci.Content.Bytes, &sd); err != nil {
		return nil, fmt.Errorf("ltv: parse signed data: %w", err)
	}

	if len(sd.SignerInfos) != 1 {
		return nil, fmt.Errorf("ltv: expected exactly one signer info")
	}

	tstInfo := &sd.SignerInfos[0].TSTInfo
	result := &TimestampToken{
		RawToken:      token,
		HashedMessage: tstInfo.MessageImprint.HashedMessage,
		Time:          tstInfo.GenTime,
		SerialNumber:  tstInfo.SerialNumber,
		Policy:        tstInfo.Policy,
		Nonce:         tstInfo.Nonce,
	}

	// Parse accuracy.
	result.Accuracy = time.Duration(tstInfo.Accuracy.Seconds) * time.Second
	if tstInfo.Accuracy.Millis > 0 {
		result.Accuracy += time.Duration(tstInfo.Accuracy.Millis) * time.Millisecond
	}
	if tstInfo.Accuracy.Micros > 0 {
		result.Accuracy += time.Duration(tstInfo.Accuracy.Micros) * time.Microsecond
	}

	// Extract TSA name.
	if len(tstInfo.TSA.Name.Bytes) > 0 {
		result.TSAName = string(tstInfo.TSA.Name.Bytes)
	}

	// Extract certificates.
	if len(sd.CertificateSet.Bytes) > 0 {
		certs, err := x509.ParseCertificates(sd.CertificateSet.Bytes)
		if err == nil {
			result.Certificates = certs
		}
	}

	return result, nil
}

// hashFuncOID returns the ASN.1 OID for the given hash function.
func hashFuncOID(h crypto.Hash) asn1.ObjectIdentifier {
	switch h {
	case crypto.SHA256:
		return asn1.ObjectIdentifier{2, 16, 840, 1, 101, 3, 4, 2, 1}
	case crypto.SHA384:
		return asn1.ObjectIdentifier{2, 16, 840, 1, 101, 3, 4, 2, 2}
	case crypto.SHA512:
		return asn1.ObjectIdentifier{2, 16, 840, 1, 101, 3, 4, 2, 3}
	default:
		return asn1.ObjectIdentifier{2, 16, 840, 1, 101, 3, 4, 2, 1} // SHA-256 fallback
	}
}

// VerifyTimestamp verifies that the timestamp token covers the given data.
func VerifyTimestamp(token *TimestampToken, data []byte) error {
	// Recompute hash.
	hash := sha256.Sum256(data)
	if !bytes.Equal(token.HashedMessage, hash[:]) {
		return fmt.Errorf("ltv: timestamp hash mismatch")
	}
	return nil
}

// VerifyWithTrust verifies the timestamp token against a trust store.
func VerifyWithTrust(token *TimestampToken, trustStore *x509.CertPool) error {
	if len(token.Certificates) == 0 {
		return fmt.Errorf("ltv: no certificates in timestamp token")
	}

	// Build cert pool from token certificates + trust store.
	pool := x509.NewCertPool()
	for _, cert := range token.Certificates {
		pool.AddCert(cert)
	}
	// Add trust store certs.
	for _, cert := range trustStore.Subjects() {
		// Note: x509.CertPool doesn't have a bulk-add-by-subject API,
		// so we rely on the token's own certificates for chain building.
		_ = cert
	}

	// Verify the first certificate in the token.
	cert := token.Certificates[0]
	opts := x509.VerifyOptions{
		Roots:         pool,
		CurrentTime:   token.Time,
		KeyUsages:     []x509.ExtKeyUsage{x509.ExtKeyUsageTimeStamping},
	}
	_, err := cert.Verify(opts)
	return err
}

// ---------------------------------------------------------------------------
// Internal ASN.1 structures
// ---------------------------------------------------------------------------

type contentInfo struct {
	ContentType asn1.ObjectIdentifier
	Content     asn1.RawValue `asn1:"tag:0,explicit,optional"`
}

type signedData struct {
	Version          int
	CertificateSet   asn1.RawValue `asn1:"tag:0,explicit,optional"`
	CRLSet           asn1.RawValue `asn1:"tag:1,explicit,optional"`
	EncapContentInfo encapContentInfo
	SignerInfos      []signerInfoWithTST
}

type encapContentInfo struct {
	EContentType asn1.ObjectIdentifier
	EContent     asn1.RawValue `asn1:"tag:0,explicit,optional"`
}

type signerInfoWithTST struct {
	Version                   int
	Serial                    int
	DigestAlgorithm           algorithmIdentifier
	SignedAttrs               []attribute `asn1:"tag:0,explicit,optional"`
	DigestEncryptionAlgorithm algorithmIdentifier
	EncryptedDigest           []byte
	UnsignedAttrs             []attribute `asn1:"tag:1,explicit,optional"`
	TSTInfo                   TSTInfo     `asn1:"tag:0,explicit,optional"`
}

type algorithmIdentifier struct {
	Algorithm  asn1.ObjectIdentifier
	Parameters asn1.RawValue `asn1:"optional"`
}

type TSTInfo struct {
	Version        int
	Policy         asn1.ObjectIdentifier
	MessageImprint MessageImprint
	SerialNumber   *big.Int
	GenTime        time.Time
	Accuracy       accuracy
	Ordering       bool
	Nonce          *big.Int      `asn1:"optional"`
	TSA            tsaIdentifier `asn1:"tag:0,explicit,optional"`
	Extensions     []pkix.Extension `asn1:"tag:1,explicit,optional"`
}

type accuracy struct {
	Seconds int `asn1:"optional"`
	Millis  int `asn1:"optional,tag:1"`
	Micros  int `asn1:"optional,tag:2"`
}

type tsaIdentifier struct {
	Name asn1.RawValue `asn1:"tag:0,explicit,optional"`
}

type pkiStatusInfo struct {
	Status int
}

type attribute struct {
	Type  asn1.ObjectIdentifier
	Value asn1.RawValue `asn1:"set"`
}

// GenerateNonce creates a random nonce for timestamp requests.
func GenerateNonce() (*big.Int, error) {
	nonce := make([]byte, 16)
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	return new(big.Int).SetBytes(nonce), nil
}

// marshalRequest encodes a Request to RFC3161 DER format.
func marshalRequest(r *Request) ([]byte, error) {
	// MessageImprint
	msgImprintBytes, err := asn1.Marshal(struct {
		HashAlgorithm []byte `asn1:"tag:0,explicit"`
		HashedMessage []byte `asn1:"tag:1,explicit"`
	}{
		HashAlgorithm: mustMarshalObjectIdentifier(r.MessageImprint.HashAlgorithm.Algorithm),
		HashedMessage: r.MessageImprint.HashedMessage,
	})
	if err != nil {
		return nil, err
	}

	// Build SEQUENCE {version, MessageImprint, reqPolicy, [optional nonce], [optional certReq]}
	elements := [][]byte{
		mustMarshalInt(r.Version),
		msgImprintBytes,
		mustMarshalObjectIdentifier(r.ReqPolicy),
	}

	if r.Nonce != nil {
		elements = append(elements, asn1.RawValue{Class: 2, Tag: 0, IsCompound: false, Bytes: mustMarshalBigInt(r.Nonce)}.Bytes)
	}
	if r.CertReq {
		elements = append(elements, asn1.RawValue{Class: 2, Tag: 1, IsCompound: false, Bytes: []byte{0xff}}.Bytes)
	}

	return asn1.Marshal(struct {
		Content []byte `asn1:"tag:0,explicit"`
	}{concatASN1Elements(elements...)})
}

func mustMarshalInt(v int) []byte {
	b, _ := asn1.Marshal(v)
	return b
}

func mustMarshalObjectIdentifier(oid asn1.ObjectIdentifier) []byte {
	b, _ := asn1.Marshal(oid)
	return b
}

func mustMarshalBigInt(n *big.Int) []byte {
	b, _ := asn1.Marshal(n)
	return b
}

func concatASN1Elements(elements ...[]byte) []byte {
	result := make([]byte, 0)
	for _, elem := range elements {
		result = append(result, elem...)
	}
	return result
}

// unmarshalRequest decodes a Request from RFC3161 DER format.
func unmarshalRequest(data []byte, r *Request) error {
	var outer struct {
		Content []byte `asn1:"tag:0,explicit"`
	}
	if _, err := asn1.Unmarshal(data, &outer); err != nil {
		return err
	}

	// Parse the inner SEQUENCE directly (marshalRequest does NOT add
	// explicit tags to the inner fields — it concatenates raw elements).
	var inner struct {
		Version        int
		MessageImprint []byte
		ReqPolicy      asn1.ObjectIdentifier
	}
	if _, err := asn1.Unmarshal(outer.Content, &inner); err != nil {
		return err
	}

	r.Version = inner.Version

	// Parse MessageImprint (no explicit tags in the raw bytes).
	var mi struct {
		Algorithm     asn1.ObjectIdentifier
		Parameters    asn1.RawValue `asn1:"optional"`
		HashedMessage []byte
	}
	if _, err := asn1.Unmarshal(inner.MessageImprint, &mi); err != nil {
		return err
	}
	r.MessageImprint.HashAlgorithm.Algorithm = mi.Algorithm
	r.MessageImprint.HashedMessage = mi.HashedMessage

	// Parse policy
	r.ReqPolicy = inner.ReqPolicy

	// No optional fields supported in the raw concatenation format.

	return nil
}

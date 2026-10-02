package service

import (
	"testing"

	"github.com/plastic-chain/backend/internal/model"
	"github.com/stretchr/testify/require"
)

func TestCertService_IssueTeamCarbon(t *testing.T) {
	db := newCertDB(t)
	svc := newCertSvc(db)

	record, err := svc.IssueTeamCarbon(50.0, 1)
	require.NoError(t, err)
	require.NotNil(t, record)
	require.Equal(t, model.CertSubjectTeam, record.SubjectType)
	require.Equal(t, uint64(0), record.SubjectID)
	require.Equal(t, 50.0, record.CarbonKg)
	require.NotEmpty(t, record.CertNo)
	require.NotEmpty(t, record.PayloadHash)
	require.NotEmpty(t, record.VerifyUrl)
}

func TestCertService_IssueTeamCarbon_Multiple(t *testing.T) {
	db := newCertDB(t)
	svc := newCertSvc(db)

	r1, err := svc.IssueTeamCarbon(10.0, 1)
	require.NoError(t, err)
	r2, err := svc.IssueTeamCarbon(20.0, 1)
	require.NoError(t, err)
	require.NotEqual(t, r1.CertNo, r2.CertNo)
}

func TestCertService_MerkleRoot_Empty(t *testing.T) {
	db := newCertDB(t)
	svc := newCertSvc(db)

	result, err := svc.MerkleRoot()
	require.NoError(t, err)
	require.NotNil(t, result)
	require.Empty(t, result.Root)
	require.Contains(t, result.Note, "暂无证书")
}

func TestCertService_MerkleRoot_WithCertificates(t *testing.T) {
	db := newCertDB(t)
	svc := newCertSvc(db)

	// Issue a few certificates to build the chain
	req := IssueCertReq{SubjectType: model.CertSubjectUser, SubjectID: 1}
	_, err := svc.IssueCert(1, req)
	require.NoError(t, err)
	_, err = svc.IssueTeamCarbon(20.0, 1)
	require.NoError(t, err)

	result, err := svc.MerkleRoot()
	require.NoError(t, err)
	require.NotNil(t, result)
	require.NotEmpty(t, result.Root)
	require.Greater(t, result.Sealed, int64(0))
	require.NotEmpty(t, result.Note)
}

func TestCertService_GenerateUniqueCertNo(t *testing.T) {
	db := newCertDB(t)
	svc := newCertSvc(db)
	ts, ok := svc.(*certService)
	require.True(t, ok)

	no, err := ts.generateUniqueCertNo()
	require.NoError(t, err)
	require.NotEmpty(t, no)
	require.Contains(t, no, "CERT-")
}

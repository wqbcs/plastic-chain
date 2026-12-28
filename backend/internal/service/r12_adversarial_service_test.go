package service

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/plastic-chain/backend/internal/model"
	"github.com/plastic-chain/backend/internal/period"
	"github.com/plastic-chain/backend/internal/repository"
)

// TestBatchCanTransitionAdversarial enumerates the invalid state-machine moves
// that the forward-only, single-step contract must reject (the happy paths and a
// couple of invalid moves are covered by processing_shop_service_test.go; this
// fills the remaining corners): backward moves, multi-step skips, same-status,
// and unknown status strings.
func TestBatchCanTransitionAdversarial(t *testing.T) {
	valid := []struct{ from, to string }{
		{model.BatchPending, model.BatchProducing},
		{model.BatchProducing, model.BatchDone},
		{model.BatchDone, model.BatchShipped},
	}
	for _, v := range valid {
		require.True(t, model.BatchCanTransition(v.from, v.to), "%s->%s should be allowed", v.from, v.to)
	}

	invalid := []struct{ from, to string }{
		{model.BatchPending, model.BatchPending},   // same status
		{model.BatchDone, model.BatchPending},      // backward 2 steps
		{model.BatchDone, model.BatchProducing},    // backward 1 step
		{model.BatchShipped, model.BatchDone},      // backward
		{model.BatchShipped, model.BatchProducing}, // backward
		{model.BatchPending, model.BatchDone},      // skip 1
		{model.BatchPending, model.BatchShipped},   // skip 2
		{model.BatchProducing, model.BatchShipped}, // skip DONE
		{model.BatchPending, "FOOBAR"},             // unknown target
		{"FOOBAR", model.BatchProducing},           // unknown source
	}
	for _, v := range invalid {
		require.False(t, model.BatchCanTransition(v.from, v.to), "%s->%s should be rejected", v.from, v.to)
	}
}

// TestIssueCertHashDeterministic verifies the payload hash is a pure function of
// its inputs (deterministic sha256) so tamper-evidence can be verified later.
func TestIssueCertHashDeterministic(t *testing.T) {
	// Build a time anchored in UTC+8 to match the service's canonical zone.
	t0 := time.Date(2025, 1, 1, 12, 0, 5, 0, period.BusinessZone)
	h1 := computeCertPayloadHash(model.CertSubjectUser, 1, 12.5, t0)
	h2 := computeCertPayloadHash(model.CertSubjectUser, 1, 12.5, t0)
	require.Equal(t, h1, h2, "hash must be deterministic for identical inputs")

	h3 := computeCertPayloadHash(model.CertSubjectUser, 1, 12.5, t0.Add(time.Second))
	require.NotEqual(t, h1, h3, "different issued_at must change the hash")

	h4 := computeCertPayloadHash(model.CertSubjectTeam, 1, 12.5, t0)
	require.NotEqual(t, h1, h4, "different subject_type must change the hash")
}

// TestIssueCertHashReproducibleAfterReload is the adversarial core for FE-5
// tamper-evidence: a verifier recomputes the canonical hash from the PERSISTED
// record (reloaded from the DB), not from the in-memory object used at issuance.
// If timestamp timezone/format is not stable across the round-trip, the hash will
// NOT reproduce -> tamper-evidence is broken.
func TestIssueCertHashReproducibleAfterReload(t *testing.T) {
	db := newCertDB(t)
	seedCertData(t, db)
	svc := newCertSvc(db)

	cert, err := svc.IssueCert(1, IssueCertReq{SubjectType: model.CertSubjectUser})
	require.NoError(t, err)

	// Simulate a later, independent verification: read the row back from the DB.
	repo := repository.NewCertRecordRepository(db)
	reloaded, err := repo.GetByCertNo(cert.CertNo)
	require.NoError(t, err)

	recomputed := computeCertPayloadHash(reloaded.SubjectType, reloaded.SubjectID, reloaded.CarbonKg, reloaded.IssuedAt)
	require.Equal(t, reloaded.PayloadHash, recomputed,
		"payload_hash must be reproducible from the persisted record (timezone/format stable)")
}

// TestIssueCertNoUnique verifies two issuances yield distinct cert_no values.
func TestIssueCertNoUnique(t *testing.T) {
	db := newCertDB(t)
	seedCertData(t, db)
	svc := newCertSvc(db)

	c1, err := svc.IssueCert(1, IssueCertReq{SubjectType: model.CertSubjectUser})
	require.NoError(t, err)
	c2, err := svc.IssueCert(1, IssueCertReq{SubjectType: model.CertSubjectUser})
	require.NoError(t, err)
	require.NotEqual(t, c1.CertNo, c2.CertNo, "two issuances must yield distinct cert_no")
}

// TestCertTeamCarbonMatchesAggregate ties the TEAM cert's carbon_kg to the
// canonical team aggregation (teamRepo.AggregateForTeams(metric=carbon, scope=all))
// — the single source of truth per docs §6.8. A regression that recomputes the
// team carbon by any other path would break this independent assertion.
func TestCertTeamCarbonMatchesAggregate(t *testing.T) {
	db := newCertDB(t)
	teamID := seedCertData(t, db)
	svc := newCertSvc(db)

	cert, err := svc.IssueCert(2, IssueCertReq{SubjectType: model.CertSubjectTeam, SubjectID: teamID})
	require.NoError(t, err)

	teamRepo := repository.NewTeamRepository(db)
	agg, err := teamRepo.AggregateForTeams([]uint64{teamID}, "all", "carbon", time.Time{}, time.Time{})
	require.NoError(t, err)
	row, ok := agg[teamID]
	require.True(t, ok, "team must appear in aggregation")
	require.Equal(t, row.Score, cert.CarbonKg,
		"TEAM cert carbon must equal AggregateForTeams(carbon, all) score for the team")
}

// TestRecordOutputTraceCodeUniquenessAndPrecheck verifies the trace-code
// uniqueness guarantee: three RecordOutput calls yield three distinct codes, and
// the service's ExistsTraceCode pre-check never returns an already-taken code.
func TestRecordOutputTraceCodeUniquenessAndPrecheck(t *testing.T) {
	db := newProcessingShopDB(t)
	_, _, srcID := seedProcessingShopData(t, db)
	svc := newProcessingShopSvc(db)
	repo := repository.NewProductionBatchRepository(db)

	var codes []string
	for i := 0; i < 3; i++ {
		b, err := svc.AllocateBatch(1, AllocateBatchReq{MaterialType: "PET", SourceRecordID: srcID})
		require.NoError(t, err)
		code, err := svc.RecordOutput(1, b.ID, RecordOutputReq{InputKg: 10, OutputKg: 8, ProductName: "g"})
		require.NoError(t, err)
		require.NotEmpty(t, code)
		codes = append(codes, code)
	}
	// All three generated codes are distinct.
	require.NotEqual(t, codes[0], codes[1])
	require.NotEqual(t, codes[1], codes[2])
	require.NotEqual(t, codes[0], codes[2])

	// Pre-check: seed a batch with a known taken trace code at the repo layer,
	// then a fresh RecordOutput must regenerate rather than reuse it.
	seeded, err := svc.AllocateBatch(1, AllocateBatchReq{MaterialType: "PET", SourceRecordID: srcID})
	require.NoError(t, err)
	require.NoError(t, repo.RecordOutput(seeded.ID, 5, 4, "seed", codes[0]))

	fresh, err := svc.AllocateBatch(1, AllocateBatchReq{MaterialType: "PET", SourceRecordID: srcID})
	require.NoError(t, err)
	code, err := svc.RecordOutput(1, fresh.ID, RecordOutputReq{InputKg: 1, OutputKg: 1, ProductName: "y"})
	require.NoError(t, err)
	require.NotEqual(t, codes[0], code, "service must regenerate rather than reuse an existing trace code")
	require.NotContains(t, codes, code, "regenerated code must be globally distinct")
}

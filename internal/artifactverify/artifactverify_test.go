package artifactverify

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"

	"github.com/Shikhyy/drevk/internal/canonical"
)

const (
	testDigest      = "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	testOtherDigest = "sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	testArtifact    = "drevk/sample-app"
	testApproved    = "release@drevk.test"
	testStaging     = "staging@drevk.test"
	testBuilder     = "https://ci.drevk.test/builder/approved"
	testBadBuilder  = "https://ci.untrusted.test/builder/other"
)

type fixture struct {
	priv        ed25519.PrivateKey
	keyID       string
	pub         string
	identity    string
	envelope    Envelope
	statement   map[string]any
	payloadByte []byte
}

func makeFixture(t *testing.T, keyID, identity, subjectName, subjectDigest, predicateType, builder string, tamperSig bool) fixture {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	stmt := map[string]any{
		"_type":         "https://in-toto.io/Statement/v1",
		"subject":       []any{map[string]any{"name": subjectName, "digest": map[string]any{"sha256": strings.TrimPrefix(subjectDigest, "sha256:")}}},
		"predicateType": predicateType,
		"predicate": map[string]any{
			"buildDefinition": map[string]any{
				"buildType":          "https://drevk.dev/build/test-release/v1",
				"externalParameters": map[string]any{"source": "fixture://repo/sample-app"},
			},
			"runDetails": map[string]any{
				"builder": map[string]any{"id": builder},
			},
		},
	}
	payload, err := json.Marshal(stmt)
	if err != nil {
		t.Fatal(err)
	}
	const payloadType = "application/vnd.in-toto+json"
	sig := ed25519.Sign(priv, pae(payloadType, payload))
	if tamperSig {
		sig[0] ^= 0xff
	}
	return fixture{
		priv:     priv,
		keyID:    keyID,
		pub:      base64.StdEncoding.EncodeToString(pub),
		identity: identity,
		envelope: Envelope{
			PayloadType: payloadType,
			Payload:     base64.StdEncoding.EncodeToString(payload),
			Signatures:  []EnvelopeSignature{{KeyID: keyID, Sig: base64.StdEncoding.EncodeToString(sig)}},
		},
		statement:   stmt,
		payloadByte: payload,
	}
}

func baseInput(fx fixture) Input {
	return Input{
		ArtifactName:   testArtifact,
		ArtifactDigest: testDigest,
		ExpectedDigest: testDigest,
		Envelope:       fx.envelope,
		Keyring: []TrustedKey{
			{KeyID: "key-release", Identity: testApproved, PublicKey: fx.pub},
		},
		Policy: Policy{
			ApprovedSigners:   []string{testApproved},
			ApprovedBuilders:  []string{testBuilder},
			RequireProvenance: true,
		},
	}
}

func TestApprovedSignerAndProvenanceAllowed(t *testing.T) {
	fx := makeFixture(t, "key-release", testApproved, testArtifact, testDigest, PredicateSLSAProvenanceV1, testBuilder, false)
	res := Verify(baseInput(fx))
	if res.Outcome != OutcomeAllow || res.RuleID != RuleAllow {
		t.Fatalf("outcome=%s rule=%s reasons=%v raw=%+v", res.Outcome, res.RuleID, res.Reasons, res.Raw)
	}
	if res.Classification != "BENIGN" {
		t.Fatalf("classification = %s", res.Classification)
	}
	if !res.SignatureValid || !res.SignerApproved || res.SignerIdentity != testApproved {
		t.Fatalf("signer fields wrong: %+v", res)
	}
	if res.Builder != testBuilder || !res.ProvenancePresent || !res.DigestMatch {
		t.Fatalf("provenance/digest fields wrong: %+v", res)
	}
	if res.Raw.Verifier != VerifierName || res.Raw.VerifierVersion != VerifierVersion || len(res.Raw.SignatureChecks) != 1 {
		t.Fatalf("raw verifier output incomplete: %+v", res.Raw)
	}
	if !canonical.ValidSHA256(res.Raw.PayloadSHA256) {
		t.Fatalf("raw payload sha256 invalid: %q", res.Raw.PayloadSHA256)
	}
}

func TestValidSignatureWithUnexpectedSignerRejected(t *testing.T) {
	fx := makeFixture(t, "key-staging", testStaging, testArtifact, testDigest, PredicateSLSAProvenanceV1, testBuilder, false)
	in := baseInput(fx)
	in.Keyring = append(in.Keyring, TrustedKey{KeyID: "key-staging", Identity: testStaging, PublicKey: fx.pub})
	res := Verify(in)
	if res.Outcome != OutcomeReject || res.RuleID != RuleUnexpectedSigner {
		t.Fatalf("outcome=%s rule=%s", res.Outcome, res.RuleID)
	}
	if !res.SignatureValid || res.SignerApproved {
		t.Fatalf("signature should be cryptographically valid but signer unapproved: %+v", res)
	}
	if res.Classification != "ARTIFACT_SIGNATURE_FAILURE" {
		t.Fatalf("classification = %s", res.Classification)
	}
}

func TestDigestMismatchRejectedWithValidSignature(t *testing.T) {
	fx := makeFixture(t, "key-release", testApproved, testArtifact, testDigest, PredicateSLSAProvenanceV1, testBuilder, false)
	in := baseInput(fx)
	in.ExpectedDigest = testOtherDigest
	res := Verify(in)
	if res.Outcome != OutcomeReject || res.RuleID != RuleDigestMismatch {
		t.Fatalf("outcome=%s rule=%s reasons=%v", res.Outcome, res.RuleID, res.Reasons)
	}
	if !res.SignatureValid || !res.SignerApproved {
		t.Fatalf("signature/signer fields unexpected: %+v", res)
	}
	if res.Classification != "ARTIFACT_SIGNATURE_FAILURE" {
		t.Fatalf("classification = %s", res.Classification)
	}
}

func TestMissingProvenanceRejected(t *testing.T) {
	fx := makeFixture(t, "key-release", testApproved, testArtifact, testDigest, "https://drevk.test/attestations/release-note/v1", "", false)
	res := Verify(baseInput(fx))
	if res.Outcome != OutcomeReject || res.RuleID != RuleMissingProvenance {
		t.Fatalf("outcome=%s rule=%s", res.Outcome, res.RuleID)
	}
	if !res.SignatureValid || !res.SignerApproved || res.ProvenancePresent {
		t.Fatalf("unexpected result fields: %+v", res)
	}
	if res.Classification != "BUILD_PROVENANCE_FAILURE" {
		t.Fatalf("classification = %s", res.Classification)
	}
}

func TestUnapprovedBuilderRejected(t *testing.T) {
	fx := makeFixture(t, "key-release", testApproved, testArtifact, testDigest, PredicateSLSAProvenanceV1, testBadBuilder, false)
	res := Verify(baseInput(fx))
	if res.Outcome != OutcomeReject || res.RuleID != RuleUnapprovedBuilder {
		t.Fatalf("outcome=%s rule=%s", res.Outcome, res.RuleID)
	}
	if !res.SignerApproved || !res.ProvenancePresent || res.BuilderApproved {
		t.Fatalf("unexpected result fields: %+v", res)
	}
	if res.Classification != "BUILD_PROVENANCE_FAILURE" {
		t.Fatalf("classification = %s", res.Classification)
	}
}

func TestInvalidSignatureRejected(t *testing.T) {
	fx := makeFixture(t, "key-release", testApproved, testArtifact, testDigest, PredicateSLSAProvenanceV1, testBuilder, true)
	res := Verify(baseInput(fx))
	if res.Outcome != OutcomeReject || res.RuleID != RuleSignatureInvalid {
		t.Fatalf("outcome=%s rule=%s", res.Outcome, res.RuleID)
	}
	if res.SignatureValid || res.SignerApproved {
		t.Fatalf("invalid sig marked valid: %+v", res)
	}
	if res.Classification != "ARTIFACT_SIGNATURE_FAILURE" {
		t.Fatalf("classification = %s", res.Classification)
	}
}

func TestRevokedKeyRejected(t *testing.T) {
	fx := makeFixture(t, "key-release", testApproved, testArtifact, testDigest, PredicateSLSAProvenanceV1, testBuilder, false)
	in := baseInput(fx)
	in.Keyring[0].Revoked = true
	res := Verify(in)
	if res.Outcome != OutcomeReject || res.RuleID != RuleKeyRevoked {
		t.Fatalf("outcome=%s rule=%s", res.Outcome, res.RuleID)
	}
	if !res.Raw.SignatureChecks[0].Revoked {
		t.Fatalf("raw output did not record revocation: %+v", res.Raw.SignatureChecks)
	}
}

func TestMissingVerifierInputFailsClosedUnknown(t *testing.T) {
	fx := makeFixture(t, "key-release", testApproved, testArtifact, testDigest, PredicateSLSAProvenanceV1, testBuilder, false)
	in := baseInput(fx)
	in.Keyring = nil
	res := Verify(in)
	if res.Outcome != OutcomeUnknown || res.RuleID != RuleMissingVerifierInput {
		t.Fatalf("outcome=%s rule=%s", res.Outcome, res.RuleID)
	}
	if res.Classification != "INSUFFICIENT_EVIDENCE" {
		t.Fatalf("classification = %s", res.Classification)
	}

	// A malformed signature must not panic or crash the verifier.
	in = baseInput(fx)
	in.Envelope.Signatures[0].Sig = "!!!not-base64!!!"
	in.Envelope.Payload = base64.StdEncoding.EncodeToString(fx.payloadByte)
	res = Verify(in)
	if res.Outcome == OutcomeAllow {
		t.Fatalf("malformed signature allowed: %+v", res)
	}
}

func TestUnexpectedStatementSubjectRejected(t *testing.T) {
	fx := makeFixture(t, "key-release", testApproved, testArtifact, testOtherDigest, PredicateSLSAProvenanceV1, testBuilder, false)
	res := Verify(baseInput(fx))
	if res.Outcome != OutcomeReject || res.RuleID != RuleSubjectDigestMismatch {
		t.Fatalf("outcome=%s rule=%s", res.Outcome, res.RuleID)
	}
	if res.Classification != "ARTIFACT_SIGNATURE_FAILURE" {
		t.Fatalf("classification = %s", res.Classification)
	}
}

func TestPayloadStatementParsedForProvenance(t *testing.T) {
	fx := makeFixture(t, "key-release", testApproved, testArtifact, testDigest, PredicateSLSAProvenanceV1, testBuilder, false)
	in := baseInput(fx)
	res := Verify(in)
	if res.Raw.PredicateType != PredicateSLSAProvenanceV1 {
		t.Fatalf("predicate type = %q", res.Raw.PredicateType)
	}
	if res.Raw.SubjectDigests["sha256"] != strings.TrimPrefix(testDigest, "sha256:") {
		t.Fatalf("subject digests = %v", res.Raw.SubjectDigests)
	}
	if res.Raw.StatementType != "https://in-toto.io/Statement/v1" {
		t.Fatalf("statement type = %q", res.Raw.StatementType)
	}
}

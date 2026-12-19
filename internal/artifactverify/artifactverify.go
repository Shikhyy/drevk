// Package artifactverify verifies local, test-only artifact signatures and
// in-toto/SLSA build provenance against an explicit trust policy.
//
// Offline fixtures use the established DSSE v1 envelope and in-toto Statement
// v1 formats with standard Ed25519 signature verification from the Go standard
// library. No custom cryptographic protocol is invented, and no private keys
// live in the repository. Missing or malformed verifier inputs fail closed to
// UNKNOWN rather than being treated as trusted.
package artifactverify

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/Shikhyy/drevk/internal/canonical"
)

const (
	// VerifierName identifies this offline fixture verifier in raw evidence.
	VerifierName = "drevk-dsse-ed25519"
	// VerifierVersion pins the envelope/statement format versions used.
	VerifierVersion = "dsse-v1/in-toto-statement-v1"

	// PredicateSLSAProvenanceV1 is the SLSA provenance v1 predicate type.
	PredicateSLSAProvenanceV1 = "https://slsa.dev/provenance/v1"

	OutcomeAllow   = "ALLOW"
	OutcomeReject  = "REJECT"
	OutcomeUnknown = "UNKNOWN"

	RuleAllow                  = "ALLOW_VERIFIED_ARTIFACT"
	RuleSignatureInvalid       = "REJECT_SIGNATURE_INVALID"
	RuleKeyRevoked             = "REJECT_KEY_REVOKED"
	RuleUnexpectedSigner       = "REJECT_UNAPPROVED_SIGNER"
	RuleDigestMismatch         = "REJECT_DIGEST_MISMATCH"
	RuleSubjectDigestMismatch  = "REJECT_SUBJECT_DIGEST_MISMATCH"
	RuleMissingProvenance      = "REJECT_MISSING_PROVENANCE"
	RuleUnapprovedBuilder      = "REJECT_UNAPPROVED_BUILDER"
	RuleMissingVerifierInput   = "UNKNOWN_MISSING_VERIFIER_INPUT"
	ClassificationBenign       = "BENIGN"
	ClassificationSignature    = "ARTIFACT_SIGNATURE_FAILURE"
	ClassificationProvenance   = "BUILD_PROVENANCE_FAILURE"
	ClassificationInsufficient = "INSUFFICIENT_EVIDENCE"
)

// Envelope is a DSSE v1 envelope.
type Envelope struct {
	PayloadType string              `json:"payloadType" yaml:"payloadType"`
	Payload     string              `json:"payload" yaml:"payload"`
	Signatures  []EnvelopeSignature `json:"signatures" yaml:"signatures"`
}

// EnvelopeSignature is one DSSE signature entry.
type EnvelopeSignature struct {
	KeyID string `json:"keyid" yaml:"keyid"`
	Sig   string `json:"sig" yaml:"sig"`
}

// TrustedKey is a verifier trust input. Identity is the signer identity the
// operator policy evaluates; KeyID selects the cryptographic key.
type TrustedKey struct {
	KeyID     string
	Identity  string
	PublicKey string
	Revoked   bool
}

// Policy is the deterministic artifact trust policy.
type Policy struct {
	ApprovedSigners   []string
	ApprovedBuilders  []string
	RequireProvenance bool
}

// Input is everything the verifier is allowed to inspect.
type Input struct {
	ArtifactName   string
	ArtifactDigest string
	ExpectedDigest string
	Envelope       Envelope
	Keyring        []TrustedKey
	Policy         Policy
}

// SignatureCheck is the raw result of checking one envelope signature.
type SignatureCheck struct {
	KeyID    string `json:"keyid"`
	KeyKnown bool   `json:"key_known"`
	Identity string `json:"identity,omitempty"`
	Valid    bool   `json:"valid"`
	Revoked  bool   `json:"revoked,omitempty"`
	Reason   string `json:"reason"`
}

// RawOutput records the verifier's raw normalized observations. It is stored
// alongside, not instead of, the policy decision.
type RawOutput struct {
	Verifier        string            `json:"verifier"`
	VerifierVersion string            `json:"verifier_version"`
	PayloadType     string            `json:"payload_type"`
	PayloadSHA256   string            `json:"payload_sha256"`
	StatementType   string            `json:"statement_type,omitempty"`
	PredicateType   string            `json:"predicate_type,omitempty"`
	SubjectName     string            `json:"subject_name,omitempty"`
	SubjectDigests  map[string]string `json:"subject_digests,omitempty"`
	Builder         string            `json:"builder,omitempty"`
	SignatureChecks []SignatureCheck  `json:"signature_checks"`
	Errors          []string          `json:"errors,omitempty"`
}

// Result is the deterministic policy outcome for one artifact.
type Result struct {
	ArtifactName      string    `json:"artifact_name"`
	ArtifactDigest    string    `json:"artifact_digest"`
	ExpectedDigest    string    `json:"expected_digest"`
	Outcome           string    `json:"outcome"`
	RuleID            string    `json:"rule_id"`
	Reasons           []string  `json:"reasons"`
	Classification    string    `json:"classification"`
	SignatureValid    bool      `json:"signature_valid"`
	SignerIdentity    string    `json:"signer_identity,omitempty"`
	SignerApproved    bool      `json:"signer_approved"`
	SubjectDigest     string    `json:"subject_digest,omitempty"`
	DigestMatch       bool      `json:"digest_match"`
	ProvenancePresent bool      `json:"provenance_present"`
	Builder           string    `json:"builder,omitempty"`
	BuilderApproved   bool      `json:"builder_approved"`
	Raw               RawOutput `json:"raw"`
}

type statement struct {
	Type          string `json:"_type"`
	PredicateType string `json:"predicateType"`
	Subject       []struct {
		Name   string            `json:"name"`
		Digest map[string]string `json:"digest"`
	} `json:"subject"`
	Predicate struct {
		BuildDefinition struct {
			BuildType string `json:"buildType"`
		} `json:"buildDefinition"`
		RunDetails struct {
			Builder struct {
				ID string `json:"id"`
			} `json:"builder"`
		} `json:"runDetails"`
	} `json:"predicate"`
}

func pae(payloadType string, payload []byte) []byte {
	prefix := fmt.Sprintf("DSSEv1 %d %s %d ", len(payloadType), payloadType, len(payload))
	out := make([]byte, 0, len(prefix)+len(payload))
	out = append(out, prefix...)
	out = append(out, payload...)
	return out
}

func newRaw(envelope Envelope) RawOutput {
	return RawOutput{
		Verifier:        VerifierName,
		VerifierVersion: VerifierVersion,
		PayloadType:     envelope.PayloadType,
		SignatureChecks: []SignatureCheck{},
	}
}

func unknown(res *Result, reason string) Result {
	res.Outcome = OutcomeUnknown
	res.RuleID = RuleMissingVerifierInput
	res.Classification = ClassificationInsufficient
	res.Reasons = append(res.Reasons, reason)
	res.Raw.Errors = append(res.Raw.Errors, reason)
	return *res
}

func reject(res *Result, rule, classification string, reason string) Result {
	res.Outcome = OutcomeReject
	res.RuleID = rule
	res.Classification = classification
	res.Reasons = append(res.Reasons, reason)
	return *res
}

func validDigest(d string) bool {
	if !strings.HasPrefix(d, "sha256:") {
		return false
	}
	return canonical.ValidSHA256(strings.TrimPrefix(d, "sha256:"))
}

// Verify runs signature, digest-binding and provenance checks against policy.
func Verify(in Input) Result {
	res := Result{
		ArtifactName:   in.ArtifactName,
		ArtifactDigest: in.ArtifactDigest,
		ExpectedDigest: in.ExpectedDigest,
		Raw:            newRaw(in.Envelope),
		Reasons:        []string{},
	}

	switch {
	case strings.TrimSpace(in.ArtifactName) == "":
		return unknown(&res, "artifact name is missing")
	case !validDigest(in.ArtifactDigest):
		return unknown(&res, "artifact digest is missing or malformed")
	case !validDigest(in.ExpectedDigest):
		return unknown(&res, "expected digest is missing or malformed")
	case len(in.Keyring) == 0:
		return unknown(&res, "trusted keyring is empty")
	case strings.TrimSpace(in.Envelope.PayloadType) == "" || strings.TrimSpace(in.Envelope.Payload) == "":
		return unknown(&res, "signed envelope payload is missing")
	}

	payload, err := base64.StdEncoding.DecodeString(in.Envelope.Payload)
	if err != nil {
		return unknown(&res, "envelope payload is not valid base64")
	}
	res.Raw.PayloadSHA256 = canonical.SHA256Hex(payload)

	type keyEntry struct {
		key      ed25519.PublicKey
		identity string
		revoked  bool
	}
	keys := make(map[string]keyEntry, len(in.Keyring))
	for _, k := range in.Keyring {
		if strings.TrimSpace(k.KeyID) == "" || strings.TrimSpace(k.PublicKey) == "" {
			return unknown(&res, "trusted key entry is missing keyid or public_key")
		}
		if _, dup := keys[k.KeyID]; dup {
			return unknown(&res, "duplicate trusted keyid "+k.KeyID)
		}
		raw, err := base64.StdEncoding.DecodeString(k.PublicKey)
		if err != nil || len(raw) != ed25519.PublicKeySize {
			return unknown(&res, "trusted public key is malformed for keyid "+k.KeyID)
		}
		keys[k.KeyID] = keyEntry{key: ed25519.PublicKey(raw), identity: k.Identity, revoked: k.Revoked}
	}

	// Parse the in-toto statement. Parsing failure does not stop signature
	// verification of the raw payload but prevents any trust conclusion.
	var stmt statement
	stmtErr := json.Unmarshal(payload, &stmt)
	if stmtErr == nil {
		res.Raw.StatementType = stmt.Type
		res.Raw.PredicateType = stmt.PredicateType
		res.Raw.Builder = stmt.Predicate.RunDetails.Builder.ID
		res.Builder = res.Raw.Builder
		if len(stmt.Subject) > 0 {
			res.Raw.SubjectName = stmt.Subject[0].Name
			res.Raw.SubjectDigests = stmt.Subject[0].Digest
			if d := stmt.Subject[0].Digest["sha256"]; d != "" {
				res.SubjectDigest = "sha256:" + d
			}
		}
	} else {
		res.Raw.Errors = append(res.Raw.Errors, "statement parse failed: "+stmtErr.Error())
	}

	// Verify signatures against the trusted keyring.
	message := pae(in.Envelope.PayloadType, payload)
	var validNonRevoked *SignatureCheck
	var validRevoked *SignatureCheck
	for _, sig := range in.Envelope.Signatures {
		check := SignatureCheck{KeyID: sig.KeyID}
		key, known := keys[sig.KeyID]
		check.KeyKnown = known
		if !known {
			check.Reason = "unknown_key"
			res.Raw.SignatureChecks = append(res.Raw.SignatureChecks, check)
			continue
		}
		check.Identity = key.identity
		check.Revoked = key.revoked
		sigBytes, err := base64.StdEncoding.DecodeString(sig.Sig)
		if err != nil || len(sigBytes) != ed25519.SignatureSize {
			check.Reason = "malformed_signature"
			res.Raw.SignatureChecks = append(res.Raw.SignatureChecks, check)
			continue
		}
		if !ed25519.Verify(key.key, message, sigBytes) {
			check.Reason = "signature_mismatch"
			res.Raw.SignatureChecks = append(res.Raw.SignatureChecks, check)
			continue
		}
		check.Valid = true
		check.Reason = "verified"
		if check.Revoked {
			check.Reason = "verified_but_key_revoked"
			if validRevoked == nil {
				c := check
				validRevoked = &c
			}
		} else if validNonRevoked == nil {
			c := check
			validNonRevoked = &c
		}
		res.Raw.SignatureChecks = append(res.Raw.SignatureChecks, check)
	}
	sort.Slice(res.Raw.SignatureChecks, func(i, j int) bool {
		return res.Raw.SignatureChecks[i].KeyID < res.Raw.SignatureChecks[j].KeyID
	})

	if validNonRevoked == nil {
		res.SignatureValid = validRevoked != nil
		if validRevoked != nil {
			res.SignerIdentity = validRevoked.Identity
			return reject(&res, RuleKeyRevoked, ClassificationSignature, "signature verifies only under a revoked trusted key")
		}
		return reject(&res, RuleSignatureInvalid, ClassificationSignature, "no signature verified against the trusted keyring")
	}
	res.SignatureValid = true
	res.SignerIdentity = validNonRevoked.Identity
	res.SignerApproved = contains(in.Policy.ApprovedSigners, validNonRevoked.Identity)
	if !res.SignerApproved {
		return reject(&res, RuleUnexpectedSigner, ClassificationSignature, "signer identity "+validNonRevoked.Identity+" is not approved by policy")
	}

	// Digest binding: requested digest, artifact digest and signed subject.
	if in.ArtifactDigest != in.ExpectedDigest {
		return reject(&res, RuleDigestMismatch, ClassificationSignature, "artifact digest does not match the expected deployment digest")
	}
	if stmtErr != nil {
		return reject(&res, RuleSubjectDigestMismatch, ClassificationSignature, "signed statement could not be parsed")
	}
	subjectMatches := false
	for _, s := range stmt.Subject {
		if s.Name == in.ArtifactName && s.Digest["sha256"] != "" && "sha256:"+s.Digest["sha256"] == in.ExpectedDigest {
			subjectMatches = true
			break
		}
	}
	res.DigestMatch = subjectMatches && in.ArtifactDigest == in.ExpectedDigest
	if !subjectMatches {
		return reject(&res, RuleSubjectDigestMismatch, ClassificationSignature, "signed statement subject does not match the expected artifact and digest")
	}

	// Provenance checks.
	hasBuilder := strings.TrimSpace(stmt.Predicate.RunDetails.Builder.ID) != ""
	res.ProvenancePresent = stmt.PredicateType == PredicateSLSAProvenanceV1 && hasBuilder
	if in.Policy.RequireProvenance && !res.ProvenancePresent {
		return reject(&res, RuleMissingProvenance, ClassificationProvenance, "required SLSA provenance v1 attestation is missing or malformed")
	}
	if res.ProvenancePresent {
		res.BuilderApproved = contains(in.Policy.ApprovedBuilders, stmt.Predicate.RunDetails.Builder.ID)
		if !res.BuilderApproved {
			return reject(&res, RuleUnapprovedBuilder, ClassificationProvenance, "provenance builder "+stmt.Predicate.RunDetails.Builder.ID+" is not approved by policy")
		}
	}

	res.Outcome = OutcomeAllow
	res.RuleID = RuleAllow
	res.Classification = ClassificationBenign
	res.Reasons = append(res.Reasons, "signature, signer identity, digest binding and build provenance satisfy policy")
	return res
}

func contains(list []string, want string) bool {
	for _, item := range list {
		if item == want {
			return true
		}
	}
	return false
}

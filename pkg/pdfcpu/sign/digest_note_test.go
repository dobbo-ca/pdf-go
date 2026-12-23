/*
Copyright 2026 The pdfcpu Authors.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

	http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package sign

import (
	"bytes"
	"crypto/sha1"
	"crypto/x509"
	"encoding/asn1"
	"encoding/hex"
	"slices"
	"testing"

	"github.com/dobbo-ca/pdf-go/pkg/pdfcpu/model"
	"github.com/dobbo-ca/pdf-go/pkg/pdfcpu/pkcs7"
	"github.com/dobbo-ca/pdf-go/pkg/pdfcpu/types"
)

func requireSHA1Note(t *testing.T, result *model.SignatureValidationResult, want bool) {
	t.Helper()
	if got := slices.Contains(result.Problems, model.SHA1DigestProblem); got != want {
		t.Fatalf("SHA-1 note present = %t, want %t; Problems=%v", got, want, result.Problems)
	}
}

// requireEmbeddedSHA1Note validates an adbe.pkcs7.sha1 style signer twice over one result.
func requireEmbeddedSHA1Note(t *testing.T, digest, data []byte) {
	t.Helper()
	issuer, issuerKey := cadesTestIssuer(t)
	cert, key := cadesTestSigner(t, issuer, issuerKey, "http://127.0.0.1/crl")
	p7, err := pkcs7.Parse(signedPKCS7Fixture(t, digest, cert, key, issuer, nil))
	if err != nil {
		t.Fatal(err)
	}
	conf := model.NewDefaultConfiguration()
	conf.Offline = true
	ctx := &model.Context{Configuration: conf, XRefTable: &model.XRefTable{}}
	result := unknownSignatureResult()
	for i := range 2 {
		err := verifyP7SignerWithContentType(t.Context(), p7.Signers[0], p7.Certificates, x509.NewCertPool(),
			digest, data, false, false, false, 0, i, result, ctx, pkcs7.OIDData, nil)
		if err != nil {
			t.Fatal(err)
		}
	}
	requireSHA1Note(t, result, true)
	if len(result.Problems) != 1 {
		t.Fatalf("got Problems %v, want the note once", result.Problems)
	}
}

func TestValidationResultNotesSHA1Digest(t *testing.T) {
	t.Run("adbe.x509.rsa_sha1", func(t *testing.T) {
		requireSHA1Note(t, p1ValidationEvidenceResult(t, nil), true)
	})

	t.Run("SHA-256 PKCS7", func(t *testing.T) {
		fixture := newFullPKCS7ValidationFixture(t, noSignedAttributes(t))
		result := unknownSignatureResult()
		result.Details.SubFilter = "adbe.pkcs7.detached"
		err := ValidatePKCS7Signatures(t.Context(), bytes.NewReader(fixture.input), fixture.sigDict,
			false, false, true, 0, fixture.roots, result, fixture.ctx)
		if err != nil {
			t.Fatal(err)
		}
		requireSHA1Note(t, result, false)
	})

	t.Run("SHA-1 detached PKCS7", func(t *testing.T) {
		issuer, issuerKey := cadesTestIssuer(t)
		cert, key := cadesTestSigner(t, issuer, issuerKey, "http://127.0.0.1/crl")
		content := []byte("detached signed data")
		digest := sha1.Sum(content)
		signedData, err := pkcs7.NewSignedData()
		if err != nil {
			t.Fatal(err)
		}
		if err := signedData.AddSignerChain(cert, key, digest[:], pkcs7.OIDDigestAlgorithmSHA1,
			[]*x509.Certificate{issuer}, pkcs7.SignerInfoConfig{}); err != nil {
			t.Fatal(err)
		}
		raw, err := signedData.Finish()
		if err != nil {
			t.Fatal(err)
		}
		p7, err := pkcs7.Parse(raw)
		if err != nil {
			t.Fatal(err)
		}
		conf := model.NewDefaultConfiguration()
		conf.Offline = true
		ctx := &model.Context{Configuration: conf, XRefTable: &model.XRefTable{}}
		result := unknownSignatureResult()
		err = verifyP7SignerWithContentType(t.Context(), p7.Signers[0], p7.Certificates, x509.NewCertPool(),
			content, content, true, false, false, 0, 0, result, ctx, pkcs7.OIDData, nil)
		if err != nil {
			t.Fatal(err)
		}
		requireSHA1Note(t, result, true)
	})

	for _, tt := range []struct {
		name    string
		imprint asn1.ObjectIdentifier
		signer  asn1.ObjectIdentifier
		want    bool
	}{
		{"SHA-1 document timestamp imprint", pkcs7.OIDDigestAlgorithmSHA1, pkcs7.OIDDigestAlgorithmSHA256, true},
		{"SHA-1 document timestamp signer", pkcs7.OIDDigestAlgorithmSHA256, pkcs7.OIDDigestAlgorithmSHA1, true},
		{"SHA-256 document timestamp", pkcs7.OIDDigestAlgorithmSHA256, pkcs7.OIDDigestAlgorithmSHA256, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			issuer, issuerKey := cadesTestIssuer(t)
			cert, _ := cadesTestSigner(t, issuer, issuerKey, "http://127.0.0.1/crl")
			var tstInfo TSTInfo
			tstInfo.MessageImprint.HashAlgorithm.Algorithm = tt.imprint
			var p7Signer pkcs7.SignerInfo
			p7Signer.DigestAlgorithm.Algorithm = tt.signer
			conf := model.NewDefaultConfiguration()
			conf.Offline = true
			result := unknownSignatureResult()
			signer := &model.Signer{}
			result.Details.AddSigner(signer)
			err := evaluateDTSTimestamp(t.Context(),
				types.Dict{"Contents": types.HexLiteral(hex.EncodeToString([]byte("token")))},
				&tstInfo, &pkcs7.PKCS7{}, p7Signer, nil, cert, []*x509.Certificate{cert},
				x509.NewCertPool(), nil, nil, signer, result,
				&model.Context{Configuration: conf, XRefTable: &model.XRefTable{}},
				localSignatureAssessment{})
			if err != nil {
				t.Fatal(err)
			}
			requireSHA1Note(t, result, tt.want)
		})
	}
}

package swarm

import (
	"bytes"
	"context"
	stdjson "encoding/json/v2"
	"errors"
	"path/filepath"
	"strings"
	"time"

	"github.com/getsops/sops/v3"
	"github.com/getsops/sops/v3/aes"
	"github.com/getsops/sops/v3/age"
	"github.com/getsops/sops/v3/cmd/sops/common"
	"github.com/getsops/sops/v3/cmd/sops/formats"
	"github.com/getsops/sops/v3/config"
	"github.com/getsops/sops/v3/decrypt"
	"github.com/getsops/sops/v3/keyservice"
	"github.com/getsops/sops/v3/stores/json"
	"github.com/getsops/sops/v3/version"
)

type (
	// SourceAgeIdentity keeps an import key local to this request.
	SourceAgeIdentity struct {
		identities age.ParsedIdentities
	}

	importAgeKeyService struct {
		identity *SourceAgeIdentity
		keyservice.Server
	}
	sourceAgeIdentityContextKey struct{}
)

func WithSourceAgeIdentity(ctx context.Context, identity *SourceAgeIdentity) context.Context {
	return context.WithValue(ctx, sourceAgeIdentityContextKey{}, identity)
}

func DecryptSourceFileWithContext(ctx context.Context, data []byte, filename string) ([]byte, error) {
	if identity, ok := ctx.Value(sourceAgeIdentityContextKey{}).(*SourceAgeIdentity); ok && encryptedSourceFormat(data, filename) != "" {
		if plaintext, err := identity.Decrypt(data, filename); err == nil {
			return plaintext, nil
		}
	}
	return DecryptSourceFile(data, filename)
}

func ParseSourceAgeKeyring(keys []string) (*SourceAgeIdentity, error) {
	keyring := &SourceAgeIdentity{}
	for _, key := range keys {
		identity, err := ParseSourceAgeIdentity(key)
		if err != nil {
			return nil, err
		}
		keyring.identities = append(keyring.identities, identity.identities...)
	}
	return keyring, nil
}

// Decrypt only the bytes that will go to Docker. The saved and cloned files stay encrypted.
func DecryptSourceFile(data []byte, filename string) ([]byte, error) {
	format := encryptedSourceFormat(data, filename)
	if format == "" {
		return data, nil
	}
	plaintext, err := decrypt.Data(data, format)
	if err != nil {
		return nil, errors.New("SOPS-encrypted file could not be decrypted; check the deployment agent's keys and file integrity")
	}
	return plaintext, nil
}

func encryptedSourceFormat(data []byte, filename string) string {
	if !bytes.Contains(data, []byte("ENC[")) {
		return ""
	}
	format := ""
	switch {
	case bytes.Contains(data, []byte(`"sops"`)):
		format = "json"
		// SOPS binary files use a JSON envelope even when the payload is plain text.
		var envelope map[string]any
		if stdjson.Unmarshal(data, &envelope) == nil && len(envelope) == 2 && !strings.EqualFold(filepath.Ext(filename), ".json") {
			if payload, ok := envelope["data"].(string); ok && strings.HasPrefix(payload, "ENC[") {
				format = "binary"
			}
		}
	case bytes.Contains(data, []byte("sops:")):
		format = "yaml"
	case bytes.Contains(data, []byte("sops_mac")):
		format = "dotenv"
		if filepath.Ext(filename) == ".ini" {
			format = "ini"
		}
	default:
		return ""
	}
	return format
}

func IsEncryptedSourceFile(data []byte, filename string) bool {
	format := encryptedSourceFormat(data, filename)
	if format == "" {
		return false
	}
	store := common.StoreForFormat(formats.FormatFromString(format), config.NewStoresConfig())
	tree, err := store.LoadEncryptedFile(data)
	return err == nil && len(tree.Metadata.KeyGroups) > 0 && strings.HasPrefix(tree.Metadata.MessageAuthenticationCode, "ENC[")
}

// EncryptSourceSecret preserves existing SOPS files and protects new plaintext before saving.
func EncryptSourceSecret(data []byte, filename, recipients string) ([]byte, error) {
	if IsEncryptedSourceFile(data, filename) {
		return data, nil
	}
	keys, err := age.MasterKeysFromRecipients(recipients)
	if err != nil || len(keys) == 0 {
		return nil, errors.New("configure valid SOPS age recipients to save a protected stack file")
	}
	group := make(sops.KeyGroup, 0, len(keys))
	for _, key := range keys {
		group = append(group, key)
	}
	var store sops.Store = json.NewBinaryStore(&config.JSONBinaryStoreConfig{Indent: 2})
	if strings.EqualFold(filepath.Ext(filename), ".json") {
		store = json.NewStore(&config.JSONStoreConfig{Indent: 2})
	}
	branches, err := store.LoadPlainFile(data)
	if err != nil {
		return nil, errors.New("secret is not valid JSON")
	}
	tree := sops.Tree{
		Branches: branches,
		Metadata: sops.Metadata{
			Version:   version.Version,
			KeyGroups: []sops.KeyGroup{group},
		},
	}
	dataKey, keyErrors := tree.GenerateDataKey()
	if len(keyErrors) != 0 {
		return nil, errors.New("SOPS could not protect the file with the configured recipients")
	}
	cipher := aes.NewCipher()
	mac, err := tree.Encrypt(dataKey, cipher)
	if err != nil {
		return nil, errors.New("SOPS could not encrypt the secret")
	}
	tree.Metadata.LastModified = time.Now().UTC()
	tree.Metadata.MessageAuthenticationCode, err = cipher.Encrypt(mac, dataKey, tree.Metadata.LastModified.Format(time.RFC3339))
	if err != nil {
		return nil, errors.New("SOPS could not authenticate the secret")
	}
	encrypted, err := store.EmitEncryptedFile(tree)
	if err != nil {
		return nil, errors.New("SOPS could not write the encrypted secret")
	}
	return encrypted, nil
}

func ParseSourceAgeIdentity(secret string) (*SourceAgeIdentity, error) {
	if len(secret) > 8192 {
		return nil, errors.New("the SOPS age identity is too long")
	}
	identity := &SourceAgeIdentity{}
	if err := identity.identities.Import(secret); err != nil || len(identity.identities) == 0 {
		return nil, errors.New("provide a valid SOPS age identity")
	}
	return identity, nil
}

func (s importAgeKeyService) Decrypt(_ context.Context, request *keyservice.DecryptRequest) (*keyservice.DecryptResponse, error) {
	key := request.GetKey().GetAgeKey()
	if key == nil {
		return nil, errors.New("the supplied identity can decrypt age keys")
	}
	master := &age.MasterKey{Recipient: key.Recipient, EncryptedKey: string(request.GetCiphertext())}
	s.identity.identities.ApplyToMasterKey(master)
	plaintext, err := master.Decrypt()
	if err != nil {
		return nil, err
	}
	return &keyservice.DecryptResponse{Plaintext: plaintext}, nil
}

func (identity *SourceAgeIdentity) Decrypt(data []byte, filename string) ([]byte, error) {
	format := encryptedSourceFormat(data, filename)
	if format == "" {
		return nil, errors.New("the file is not a SOPS envelope")
	}
	store := common.StoreForFormat(formats.FormatFromString(format), config.NewStoresConfig())
	tree, err := store.LoadEncryptedFile(data)
	if err != nil {
		return nil, err
	}
	_, err = common.DecryptTree(common.DecryptTreeOpts{
		Tree: &tree, Cipher: aes.NewCipher(),
		KeyServices: []keyservice.KeyServiceClient{keyservice.NewCustomLocalClient(importAgeKeyService{identity: identity})},
	})
	if err != nil {
		return nil, err
	}
	return store.EmitPlainFile(tree.Branches)
}

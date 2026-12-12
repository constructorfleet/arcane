package stacks

import (
	"context"
	"errors"
	"strings"

	"filippo.io/age"
	"github.com/moby/moby/api/types/system"
	"github.com/moby/moby/client"
	"gorm.io/gorm/clause"

	"kit.getarcane.app/sys/crypto"

	"getarcane.dev/arcane/v3/internal/common"
	libswarm "getarcane.dev/arcane/v3/pkg/swarm"
)

type (
	swarmSOPSKey struct {
		ClusterID         string `gorm:"primaryKey"`
		Recipient         string `gorm:"primaryKey"`
		EncryptedIdentity string
	}

	clusterSOPSContextKey struct{}

	clusterSOPSContext struct {
		recipients string
	}
)

func (s *Service) LocalManagerClusterID(ctx context.Context) (string, error) {
	info, err := s.docker.Call(ctx, func(ctx context.Context, dockerClient *client.Client) (system.Info, error) {
		result, err := dockerClient.Info(ctx, client.InfoOptions{})
		return result.Info, err
	})
	if err != nil {
		return "", err
	}
	if !info.Swarm.ControlAvailable || info.Swarm.Cluster == nil || info.Swarm.Cluster.ID == "" {
		return "", common.Classify(common.ErrBadRequest, errors.New("a Swarm manager is required"))
	}
	return info.Swarm.Cluster.ID, nil
}

func (s *Service) StoreClusterSOPSKey(ctx context.Context, clusterID, identity string) error {
	identity = strings.TrimSpace(identity)
	if len(identity) > 256 || clusterID == "" {
		return common.Classify(common.ErrBadRequest, errors.New("supply one valid private age key"))
	}
	key, err := age.ParseX25519Identity(identity)
	if err != nil {
		return common.Classify(common.ErrBadRequest, errors.New("supply one valid private age key"))
	}
	encrypted, err := crypto.Encrypt(key.String())
	if err != nil {
		return errors.New("could not protect the age key")
	}
	record := swarmSOPSKey{ClusterID: clusterID, Recipient: key.Recipient().String(), EncryptedIdentity: encrypted}
	return s.db.WithContext(ctx).Clauses(clause.OnConflict{DoNothing: true}).Create(&record).Error
}

// EnsureClusterSOPSKey creates a dedicated deployment identity for an unconfigured cluster.
func (s *Service) EnsureClusterSOPSKey(ctx context.Context, clusterID string) (bool, error) {
	s.sopsKeyMu.Lock()
	defer s.sopsKeyMu.Unlock()
	recipients, err := s.ListClusterSOPSKeys(ctx, clusterID)
	if err != nil || len(recipients) > 0 {
		return false, err
	}
	identity, err := age.GenerateX25519Identity()
	if err != nil {
		return false, err
	}
	if storeErr := s.StoreClusterSOPSKey(ctx, clusterID, identity.String()); storeErr != nil {
		return false, storeErr
	}
	return true, nil
}

func (s *Service) ListClusterSOPSKeys(ctx context.Context, clusterID string) ([]string, error) {
	recipients := []string{}
	err := s.db.WithContext(ctx).Model(&swarmSOPSKey{}).Where("cluster_id = ?", clusterID).
		Order("recipient").Pluck("recipient", &recipients).Error
	return recipients, err
}

func (s *Service) clusterSOPS(ctx context.Context) (context.Context, error) {
	if _, loaded := ctx.Value(clusterSOPSContextKey{}).(clusterSOPSContext); loaded || s.db == nil {
		return ctx, nil
	}
	hasKeys, err := s.HasClusterSOPSKeys(ctx)
	if err != nil {
		return ctx, err
	}
	scope := clusterSOPSContext{}
	if !hasKeys {
		return context.WithValue(ctx, clusterSOPSContextKey{}, scope), nil
	}
	clusterID, _ := ctx.Value(clusterSourceScopeKey{}).(string)
	if clusterID == "" {
		clusterID, err = s.LocalManagerClusterID(ctx)
		if err != nil {
			return ctx, err
		}
	}
	keys, recipients, err := s.ClusterSOPSIdentities(ctx, clusterID)
	if err != nil {
		return ctx, err
	}
	if len(keys) == 0 {
		return context.WithValue(ctx, clusterSOPSContextKey{}, scope), nil
	}
	identity, err := libswarm.ParseSourceAgeKeyring(keys)
	if err != nil {
		return ctx, err
	}
	scope.recipients = strings.Join(recipients, ",")
	ctx = libswarm.WithSourceAgeIdentity(ctx, identity)
	return context.WithValue(ctx, clusterSOPSContextKey{}, scope), nil
}

// ClusterSOPSIdentities is used only inside the server and across authenticated manager-agent tunnels.
func (s *Service) ClusterSOPSIdentities(ctx context.Context, clusterID string) ([]string, []string, error) {
	var records []swarmSOPSKey
	if err := s.db.WithContext(ctx).Where("cluster_id = ?", clusterID).Order("recipient").Find(&records).Error; err != nil {
		return nil, nil, err
	}
	keys := make([]string, 0, len(records))
	recipients := make([]string, 0, len(records))
	for _, record := range records {
		key, err := crypto.Decrypt(record.EncryptedIdentity)
		if err != nil {
			return nil, nil, errors.New("could not unlock the cluster's stored age keys")
		}
		keys = append(keys, key)
		recipients = append(recipients, record.Recipient)
	}
	return keys, recipients, nil
}

func (s *Service) HasClusterSOPSKeys(ctx context.Context) (bool, error) {
	var records []swarmSOPSKey
	err := s.db.WithContext(ctx).Select("recipient").Limit(1).Find(&records).Error
	return len(records) > 0, err
}

func (s *Service) sopsRecipients(ctx context.Context) string {
	scope, _ := ctx.Value(clusterSOPSContextKey{}).(clusterSOPSContext)
	if scope.recipients != "" {
		return scope.recipients
	}
	return s.settingsService.GetStringSetting(ctx, "swarmSopsAgeRecipients")
}

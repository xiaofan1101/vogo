package agentmanager

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	"vogo/internal/security/agentsecret"
)

const agentManagerEncryptionMigrationBatchSize = 200

type agentManagerEncryptionMigrationStats struct {
	Scanned      int
	Migrated     int
	RemainingOld int
}

type agentManagerEncryptionTenant struct {
	Id string `json:"id"`
}

func (s *Service) migrateAgentManagerEncryptionKeyring(ctx context.Context, keyring agentsecret.Keyring) error {
	preflight, err := s.preflightAgentManagerEncryptionKeyring(ctx, keyring)
	if err != nil {
		return fmt.Errorf("preflight Agent Manager encryption key migration: %w", err)
	}
	migrated, err := s.applyAgentManagerEncryptionKeyringMigration(ctx, keyring)
	if err != nil {
		return fmt.Errorf("apply Agent Manager encryption key migration: %w", err)
	}
	audit, err := s.auditAgentManagerEncryptionKeyring(ctx, keyring)
	if err != nil {
		return fmt.Errorf("audit Agent Manager encryption key migration: %w", err)
	}
	if audit.RemainingOld != 0 {
		return fmt.Errorf("Agent Manager encryption key migration audit found %d envelopes not using the primary key", audit.RemainingOld)
	}
	g.Log().Infof(ctx,
		"Agent Manager encryption key migration completed preflight_scanned=%d migrated=%d audited=%d remaining_old=%d",
		preflight.Scanned, migrated.Migrated, audit.Scanned, audit.RemainingOld,
	)
	return nil
}

func (s *Service) preflightAgentManagerEncryptionKeyring(ctx context.Context, keyring agentsecret.Keyring) (agentManagerEncryptionMigrationStats, error) {
	return s.inspectAgentManagerEncryptionKeyring(ctx, keyring)
}

func (s *Service) auditAgentManagerEncryptionKeyring(ctx context.Context, keyring agentsecret.Keyring) (agentManagerEncryptionMigrationStats, error) {
	return s.inspectAgentManagerEncryptionKeyring(ctx, keyring)
}

func (s *Service) inspectAgentManagerEncryptionKeyring(ctx context.Context, keyring agentsecret.Keyring) (agentManagerEncryptionMigrationStats, error) {
	stats := agentManagerEncryptionMigrationStats{}
	record, exists, err := s.gatewayRecordForEncryptionMigration(ctx)
	if err != nil {
		return stats, err
	}
	if exists {
		plaintext, needsRotation, decryptErr := agentsecret.DecryptWithKeyring(keyring, consts.DefaultTenantId, 0,
			agentsecret.PurposeGatewayTLSPrivateKey, record.PrivateKeyEnvelope)
		if decryptErr != nil {
			return stats, fmt.Errorf("inspect Agent Gateway TLS private key envelope: %w", decryptErr)
		}
		clear(plaintext)
		stats.Scanned++
		if needsRotation {
			stats.RemainingOld++
		}
	}

	err = s.forEachAgentManagerEncryptionTenant(ctx, func(tenantID string) error {
		tenantStats, inspectErr := s.inspectTenantEncryptionKeyring(ctx, keyring, tenantID)
		stats.Scanned += tenantStats.Scanned
		stats.RemainingOld += tenantStats.RemainingOld
		return inspectErr
	})
	return stats, err
}

func (s *Service) gatewayRecordForEncryptionMigration(ctx context.Context) (gatewayCertificateRecord, bool, error) {
	record, exists, err := s.gatewayRecordLoader(ctx)
	if err == nil {
		return record, exists, nil
	}
	s.mu.RLock()
	fileFallbackLoaded := s.gatewayCertificateSource == "file" && s.gatewayCertificate != nil
	s.mu.RUnlock()
	if fileFallbackLoaded {
		return gatewayCertificateRecord{}, false, nil
	}
	return gatewayCertificateRecord{}, exists, err
}

// forEachAgentManagerEncryptionTenant 遍历全部租户，包括已删除、可从回收站恢复的租户；迁移和预检同样覆盖已软删除的
// CA 和配置，否则移除旧密钥后再恢复这些数据就无法解密。
func (s *Service) forEachAgentManagerEncryptionTenant(ctx context.Context, visit func(string) error) error {
	cursor := ""
	for {
		var tenants []agentManagerEncryptionTenant
		if err := g.DB().Ctx(ctx).Raw(`
			SELECT id FROM public.tenant
			 WHERE id>$1
			 ORDER BY id
			 LIMIT $2
		`, cursor, agentManagerEncryptionMigrationBatchSize).Scan(&tenants); err != nil {
			return err
		}
		if len(tenants) == 0 {
			return nil
		}
		for _, tenant := range tenants {
			if err := ctx.Err(); err != nil {
				return err
			}
			if err := visit(tenant.Id); err != nil {
				return fmt.Errorf("tenant %s: %w", safeLogValue(tenant.Id), err)
			}
		}
		cursor = tenants[len(tenants)-1].Id
	}
}

func (s *Service) inspectTenantEncryptionKeyring(ctx context.Context, keyring agentsecret.Keyring, tenantID string) (agentManagerEncryptionMigrationStats, error) {
	stats := agentManagerEncryptionMigrationStats{}
	cursor := int64(0)
	for {
		processed := 0
		batch := agentManagerEncryptionMigrationStats{}
		err := s.withAnyTenant(ctx, tenantID, func(txCtx context.Context, tx gdb.TX) error {
			var rows []entity.AgentCertificateAuthority
			if err := tx.Model(dao.AgentCertificateAuthority.Table()).Ctx(txCtx).Unscoped().
				Fields("id,private_key_ciphertext").Where("tenant_id", tenantID).
				Where("id>?", cursor).Order("id ASC").
				Limit(agentManagerEncryptionMigrationBatchSize).Scan(&rows); err != nil {
				return err
			}
			processed = len(rows)
			for _, row := range rows {
				cursor = row.Id
				if row.PrivateKeyCiphertext == nil || strings.TrimSpace(row.PrivateKeyCiphertext.String()) == "" {
					continue
				}
				envelope, err := decodeSecretEnvelope(row.PrivateKeyCiphertext)
				if err != nil {
					return fmt.Errorf("inspect CA %d private key envelope: %w", row.Id, err)
				}
				needsRotation, err := inspectCAPrivateKeyEnvelope(keyring, tenantID, row.Id, envelope)
				if err != nil {
					return fmt.Errorf("inspect CA %d private key envelope: %w", row.Id, err)
				}
				batch.Scanned++
				if needsRotation {
					batch.RemainingOld++
				}
			}
			return nil
		})
		if err != nil {
			return stats, err
		}
		stats.Scanned += batch.Scanned
		stats.RemainingOld += batch.RemainingOld
		if processed < agentManagerEncryptionMigrationBatchSize {
			break
		}
	}

	cursor = 0
	for {
		processed := 0
		batch := agentManagerEncryptionMigrationStats{}
		err := s.withAnyTenant(ctx, tenantID, func(txCtx context.Context, tx gdb.TX) error {
			var rows []entity.AgentConfiguration
			if err := tx.Model(dao.AgentConfiguration.Table()).Ctx(txCtx).Unscoped().
				Fields("id,settings").Where("tenant_id", tenantID).
				Where("id>?", cursor).Order("id ASC").
				Limit(agentManagerEncryptionMigrationBatchSize).Scan(&rows); err != nil {
				return err
			}
			processed = len(rows)
			for _, row := range rows {
				cursor = row.Id
				settings, err := jsonObject(row.Settings)
				if err != nil {
					return fmt.Errorf("inspect Agent configuration %d settings: %w", row.Id, err)
				}
				scanned, old, err := inspectConfigurationSecretEnvelopes(keyring, tenantID, row.Id, settings)
				if err != nil {
					return fmt.Errorf("inspect Agent configuration %d secret envelopes: %w", row.Id, err)
				}
				batch.Scanned += scanned
				batch.RemainingOld += old
			}
			return nil
		})
		if err != nil {
			return stats, err
		}
		stats.Scanned += batch.Scanned
		stats.RemainingOld += batch.RemainingOld
		if processed < agentManagerEncryptionMigrationBatchSize {
			return stats, nil
		}
	}
}

func inspectCAPrivateKeyEnvelope(keyring agentsecret.Keyring, tenantID string, authorityID int64, envelope agentsecret.Envelope) (bool, error) {
	plaintext, needsRotation, err := agentsecret.DecryptWithKeyring(keyring, tenantID, authorityID,
		agentsecret.PurposeCAPrivateKey, envelope)
	clear(plaintext)
	return needsRotation, err
}

func inspectConfigurationSecretEnvelopes(keyring agentsecret.Keyring, tenantID string, configurationID int64, settings map[string]any) (scanned, old int, err error) {
	copySettings, err := cloneAgentManagerSettings(settings)
	if err != nil {
		return 0, 0, err
	}
	stored, err := parseStoredSecretSettings(copySettings)
	if err != nil || stored == nil {
		return 0, 0, err
	}
	for _, item := range stored.Items {
		for purpose, envelope := range map[string]*agentsecret.Envelope{
			secretValuePurpose(item.Key): item.ValueEnvelope,
			secretAuthPurpose(item.Key):  item.AuthEnvelope,
		} {
			if envelope == nil {
				continue
			}
			plaintext, needsRotation, decryptErr := agentsecret.DecryptWithKeyring(keyring, tenantID, configurationID, purpose, *envelope)
			if decryptErr != nil {
				return scanned, old, decryptErr
			}
			clear(plaintext)
			scanned++
			if needsRotation {
				old++
			}
		}
	}
	return scanned, old, nil
}

func cloneAgentManagerSettings(settings map[string]any) (map[string]any, error) {
	if settings == nil {
		return map[string]any{}, nil
	}
	raw, err := json.Marshal(settings)
	if err != nil {
		return nil, err
	}
	result := make(map[string]any)
	if err = json.Unmarshal(raw, &result); err != nil {
		return nil, err
	}
	return result, nil
}

func (s *Service) applyAgentManagerEncryptionKeyringMigration(ctx context.Context, keyring agentsecret.Keyring) (agentManagerEncryptionMigrationStats, error) {
	stats, err := s.migrateGatewayEncryptionKeyring(ctx, keyring)
	if err != nil {
		return stats, err
	}
	err = s.forEachAgentManagerEncryptionTenant(ctx, func(tenantID string) error {
		tenantStats, migrateErr := s.migrateTenantEncryptionKeyring(ctx, keyring, tenantID)
		stats.Scanned += tenantStats.Scanned
		stats.Migrated += tenantStats.Migrated
		return migrateErr
	})
	return stats, err
}

func (s *Service) migrateGatewayEncryptionKeyring(ctx context.Context, keyring agentsecret.Keyring) (agentManagerEncryptionMigrationStats, error) {
	stats := agentManagerEncryptionMigrationStats{}
	for attempt := 0; attempt < 3; attempt++ {
		record, exists, err := s.gatewayRecordForEncryptionMigration(ctx)
		if err != nil || !exists {
			return stats, err
		}
		plaintext, needsRotation, err := agentsecret.DecryptWithKeyring(keyring, consts.DefaultTenantId, 0,
			agentsecret.PurposeGatewayTLSPrivateKey, record.PrivateKeyEnvelope)
		if err != nil {
			return stats, err
		}
		stats.Scanned = 1
		if !needsRotation {
			clear(plaintext)
			return stats, nil
		}
		rotatedEnvelope, err := agentsecret.EncryptWithKeyring(keyring, consts.DefaultTenantId, 0,
			agentsecret.PurposeGatewayTLSPrivateKey, plaintext)
		clear(plaintext)
		if err != nil {
			return stats, err
		}
		rotated := record
		rotated.PrivateKeyEnvelope = rotatedEnvelope
		stored, err := s.gatewayRecordRotator(ctx, record, rotated)
		if err != nil {
			return stats, err
		}
		if stored {
			stats.Migrated = 1
			return stats, nil
		}
	}
	return stats, errGatewayCertificateRecordChanged
}

func (s *Service) migrateTenantEncryptionKeyring(ctx context.Context, keyring agentsecret.Keyring, tenantID string) (agentManagerEncryptionMigrationStats, error) {
	stats := agentManagerEncryptionMigrationStats{}
	cursor := int64(0)
	for {
		processed := 0
		batch := agentManagerEncryptionMigrationStats{}
		err := s.withAnyTenant(ctx, tenantID, func(txCtx context.Context, tx gdb.TX) error {
			var rows []entity.AgentCertificateAuthority
			if err := tx.Model(dao.AgentCertificateAuthority.Table()).Ctx(txCtx).Unscoped().
				Fields("id,private_key_ciphertext").Where("tenant_id", tenantID).
				Where("id>?", cursor).Order("id ASC").
				Limit(agentManagerEncryptionMigrationBatchSize).LockUpdate().Scan(&rows); err != nil {
				return err
			}
			processed = len(rows)
			for _, row := range rows {
				cursor = row.Id
				if row.PrivateKeyCiphertext == nil || strings.TrimSpace(row.PrivateKeyCiphertext.String()) == "" {
					continue
				}
				envelope, err := decodeSecretEnvelope(row.PrivateKeyCiphertext)
				if err != nil {
					return err
				}
				plaintext, needsRotation, err := agentsecret.DecryptWithKeyring(keyring, tenantID, row.Id,
					agentsecret.PurposeCAPrivateKey, envelope)
				if err != nil {
					return err
				}
				batch.Scanned++
				if !needsRotation {
					clear(plaintext)
					continue
				}
				rotated, err := agentsecret.EncryptWithKeyring(keyring, tenantID, row.Id,
					agentsecret.PurposeCAPrivateKey, plaintext)
				clear(plaintext)
				if err != nil {
					return err
				}
				if _, err = tx.Model(dao.AgentCertificateAuthority.Table()).Ctx(txCtx).Unscoped().
					Where(do.AgentCertificateAuthority{Id: row.Id, TenantId: tenantID}).
					Data(do.AgentCertificateAuthority{PrivateKeyCiphertext: gjson.New(rotated)}).Update(); err != nil {
					return err
				}
				batch.Migrated++
			}
			return nil
		})
		if err != nil {
			return stats, err
		}
		stats.Scanned += batch.Scanned
		stats.Migrated += batch.Migrated
		if processed < agentManagerEncryptionMigrationBatchSize {
			break
		}
	}

	cursor = 0
	for {
		processed := 0
		batch := agentManagerEncryptionMigrationStats{}
		err := s.withAnyTenant(ctx, tenantID, func(txCtx context.Context, tx gdb.TX) error {
			var rows []entity.AgentConfiguration
			if err := tx.Model(dao.AgentConfiguration.Table()).Ctx(txCtx).Unscoped().
				Fields("id,settings").Where("tenant_id", tenantID).
				Where("id>?", cursor).Order("id ASC").
				Limit(agentManagerEncryptionMigrationBatchSize).LockUpdate().Scan(&rows); err != nil {
				return err
			}
			processed = len(rows)
			for _, row := range rows {
				cursor = row.Id
				settings, err := jsonObject(row.Settings)
				if err != nil {
					return err
				}
				scanned, old, err := inspectConfigurationSecretEnvelopes(keyring, tenantID, row.Id, settings)
				if err != nil {
					return err
				}
				batch.Scanned += scanned
				rotatedSettings, changed, err := rotateConfigurationSecretSettings(keyring, tenantID, row.Id, settings)
				if err != nil {
					return err
				}
				if !changed {
					continue
				}
				if _, err = tx.Model(dao.AgentConfiguration.Table()).Ctx(txCtx).Unscoped().
					Where(do.AgentConfiguration{Id: row.Id, TenantId: tenantID}).
					Data(do.AgentConfiguration{Settings: gjson.New(rotatedSettings)}).Update(); err != nil {
					return err
				}
				batch.Migrated += old
			}
			return nil
		})
		if err != nil {
			return stats, err
		}
		stats.Scanned += batch.Scanned
		stats.Migrated += batch.Migrated
		if processed < agentManagerEncryptionMigrationBatchSize {
			return stats, nil
		}
	}
}

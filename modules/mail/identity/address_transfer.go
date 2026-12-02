package identity

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"

	"github.com/anas-project/ANAS/internal/directorymail"
)

// These typed methods have no public request decoder. The coordinator separately
// holds real current Mail and Portal authority and the durable full tuple.
func (m *AddressManager) TransferPolicyVersion() string {
	if m == nil {
		return ""
	}
	raw, e := json.Marshal(struct {
		Base, Users string
		Policy      directorymail.Policy
	}{m.reader.config.BaseDN, m.reader.config.UsersDN, m.policy})
	if e != nil {
		return ""
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}
func (m *AddressManager) TransferClaim(ctx context.Context, actor, owner, address string) (directorymail.TransferClaimFact, error) {
	guid, e := m.target(ctx, actor, owner)
	if e != nil {
		return directorymail.TransferClaimFact{}, e
	}
	d, close, e := m.open(ctx, false, func() error { return ctx.Err() })
	if e != nil {
		return directorymail.TransferClaimFact{}, e
	}
	defer close()
	return d.InspectTransferClaim(owner, guid, address)
}
func (m *AddressManager) TransferTargetIntent(ctx context.Context, p directorymail.TransferPreparation) (directorymail.AccountIntent, error) {
	if !p.Valid() {
		return directorymail.AccountIntent{}, directorymail.ErrConflict
	}
	d, close, e := m.open(ctx, false, func() error { return ctx.Err() })
	if e != nil {
		return directorymail.AccountIntent{}, e
	}
	defer close()
	return d.PreparedTransferIntent(p)
}
func (m *AddressManager) TransferRetained(ctx context.Context, record directorymail.TransferRecord, fromGUID, managementVersion string, intent directorymail.AccountIntent, check func() error) (string, error) {
	if check == nil || check() != nil {
		return "", directorymail.ErrDenied
	}
	guid, e := m.target(ctx, record.Actor, record.FromOwner)
	if e != nil || guid != fromGUID {
		return "", directorymail.ErrDenied
	}
	d, close, e := m.open(ctx, true, func() error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return check()
	})
	if e != nil {
		return "", e
	}
	defer close()
	return d.TransferRetainedClaim(record, fromGUID, managementVersion, intent)
}
func (m *AddressManager) ReadTransfer(ctx context.Context, record directorymail.TransferRecord, intent directorymail.AccountIntent) (string, error) {
	d, close, e := m.open(ctx, false, func() error { return ctx.Err() })
	if e != nil {
		return "", e
	}
	defer close()
	return d.ReadTransferredClaim(record, intent)
}

func (m *AddressManager) TransferActorGUID(ctx context.Context, actor string) (string, error) {
	return m.target(ctx, actor, actor)
}

func (m *AddressManager) TransferManagementResult(ctx context.Context, actor, owner, address string, request directorymail.MailRequest) (directorymail.TransferClaimFact, error) {
	guid, e := m.target(ctx, actor, owner)
	if e != nil {
		return directorymail.TransferClaimFact{}, e
	}
	d, close, e := m.open(ctx, false, func() error { return ctx.Err() })
	if e != nil {
		return directorymail.TransferClaimFact{}, e
	}
	defer close()
	return d.ObserveTransferManagementResult(owner, guid, address, actor, request)
}

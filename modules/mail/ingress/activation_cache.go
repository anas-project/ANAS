package ingress

import (
	"context"
	"github.com/anas-project/ANAS/modules/mail/store"
	"time"
)

// Production Store always supplies this gate. Protocol-only fake ledgers have
// no staged source capability and retain their existing adapter contract.
func ingressCacheStamp(ctx context.Context, ledger any, source, generation string) (store.IngressPublicationStamp, error) {
	if gate, ok := ledger.(interface {
		IngressPublicationStamp(context.Context, string, string) (store.IngressPublicationStamp, error)
	}); ok {
		work, done := context.WithTimeout(ctx, 3*time.Second)
		defer done()
		return gate.IngressPublicationStamp(work, source, generation)
	}
	return store.IngressPublicationStamp{}, nil
}

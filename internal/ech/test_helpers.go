package ech

import (
	"context"
)

type FakeHTTPSResolver struct {
	Records []HTTPSRecord
	Err     error
	Queries []string
}

func (r *FakeHTTPSResolver) LookupHTTPS(_ context.Context, domain string) ([]HTTPSRecord, error) {
	r.Queries = append(r.Queries, domain)
	if r.Err != nil {
		return nil, r.Err
	}
	out := make([]HTTPSRecord, len(r.Records))
	copy(out, r.Records)
	return out, nil
}

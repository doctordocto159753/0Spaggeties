package defaults

import (
	"falafel/internal/config"
	"falafel/internal/profile"
	profmhr "falafel/internal/profile/mhrbridge"
	profpostchi "falafel/internal/profile/postchiha"
	profreality "falafel/internal/profile/reality"
)

func NewRegistry() (*profile.Registry, error) {
	r := profile.NewRegistry()
	for _, f := range []profile.Factory{
		profpostchi.Factory{},
		profreality.Factory{},
		profmhr.Factory{},
		profile.NationalFactory(),
		profile.NotImplementedFactory(config.ProfileCDNFinalizer),
	} {
		if err := r.Register(f); err != nil {
			return nil, err
		}
	}
	return r, nil
}

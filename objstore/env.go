package objstore

import (
	"fmt"
	"os"
	"strings"
)

// NewFromEnv builds a [Client] from the environment. Pass [Public] or [Private] for object access.
func NewFromEnv(access Access) (*Client, error) {
	if access != Public && access != Private {
		return nil, fmt.Errorf("objstore: NewFromEnv: pass objstore.Public or objstore.Private")
	}
	app := strings.TrimSpace(os.Getenv("TONI_APP_NAME"))
	if app == "" {
		return nil, envMissing("TONI_APP_NAME")
	}
	env := strings.TrimSpace(os.Getenv("TONI_ENV"))
	local := isLocalEnv(env)

	if local && access == Private {
		return nil, fmt.Errorf("objstore: cannot use objstore.Private with TONI_ENV=local; use objstore.Public for local dev")
	}

	var secret, sdk string
	if !local {
		secret = strings.TrimSpace(os.Getenv("TONI_SECRET"))
		if secret == "" {
			return nil, envMissing("TONI_SECRET")
		}
		sdk = strings.TrimSpace(os.Getenv("TONI_SDK_URL"))
		if sdk == "" {
			return nil, envMissing("TONI_SDK_URL")
		}
	} else {
		secret = strings.TrimSpace(os.Getenv("TONI_SECRET"))
		sdk = strings.TrimSpace(os.Getenv("TONI_SDK_URL"))
	}

	pub := strings.TrimSpace(os.Getenv("TONI_PUBLIC_STORAGE_BASE_URL"))
	needPublicBase := local || (!local && access == Public)
	if needPublicBase && pub == "" {
		return nil, envMissing("TONI_PUBLIC_STORAGE_BASE_URL")
	}

	localRoot := strings.TrimSpace(os.Getenv("TONI_LOCAL_STORAGE_DIR"))

	return New(Config{
		AppName:       app,
		Secret:        secret,
		SDKURL:        sdk,
		PublicBaseURL: pub,
		Access:        access,
		Env:           env,
		LocalRoot:     localRoot,
	})
}

// MustFromEnv is like [NewFromEnv] but panics on configuration error.
func MustFromEnv(access Access) *Client {
	c, err := NewFromEnv(access)
	if err != nil {
		panic(err)
	}
	return c
}

func envMissing(name string) error {
	return fmt.Errorf("objstore: required environment variable %q is not set", name)
}

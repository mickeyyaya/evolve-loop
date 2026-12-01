package ship

import (
	"context"
	"fmt"
	"io"
	"os"
	"runtime"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/credsource"
)

const (
	credentialProbeTimeout = 5 * time.Second
	shadowLinePrefix       = "credsource shadow: "
)

func (p *Phase) HasCredentialSource() bool { return p.credentialSource != nil }

func (o *Options) observeCredential(ctx context.Context) {
	ctx, cancel := context.WithTimeout(ctx, credentialProbeTimeout)
	defer cancel()
	credsource.Observe(ctx, o.CredentialSource, o.reportCredential)
}

func (o *Options) reportCredential(name string, err error) {
	if o.Stderr == nil {
		return
	}
	status := "ok"
	if err != nil {
		status = err.Error()
	}
	fmt.Fprintf(o.Stderr, shadowLinePrefix+"%s: %s\n", name, status)
}

func HostCredentialSource(warn io.Writer) credsource.Source {
	return hostCredentialSource(runtime.GOOS, os.UserHomeDir, warn)
}

func hostCredentialSource(goos string, home func() (string, error), warn io.Writer) credsource.Source {
	dir, err := home()
	if err != nil {
		fmt.Fprintf(warn, shadowLinePrefix+"off: %v\n", err)
		return nil
	}
	src, err := credsource.ForOS(goos, credsource.ExecRunner, credsource.HomeFile(dir))
	if err != nil {
		fmt.Fprintf(warn, shadowLinePrefix+"off: %v\n", err)
		return nil
	}
	return src
}
